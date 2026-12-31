package signals

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"keystone/internal/audit"
	"keystone/internal/google"
	"keystone/internal/knowledge/facts"
	"keystone/internal/problems"
	"keystone/internal/seam"
	"keystone/internal/sorting"
	"keystone/internal/state"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/internal/unattended"
	"keystone/settings"
)

// The settings of the quick pass (P22-11), in settings/brief.json.
const (
	KeySortPrompt    = "signals.sort_prompt"
	KeySortTick      = "signals.sort_tick"
	KeySortTokens    = "signals.sort_answer_tokens"
	KeyBodyMax       = "signals.body_max_chars"
	KeyModelRetry    = "signals.model_retry"
	KeyModelGone     = "signals.model_gone_after"
	KeyTries         = "signals.tries"
	metaGoneSince    = "signals.model_gone_since"
	metaHoldUntil    = "signals.model_hold_until"
	aRound           = 20  // the most messages of one person a model sorts before the next person's turn
	aLook            = 500 // the most that waits that is looked at in one round
	asksAtOnce       = 2   // an answer that does not read is asked for once more at once
	knownMost        = 8
	readTimeout      = time.Minute
	fromMailRefParts = "/"
)

// The problems of the quick pass, on the person's list.
const (
	ProblemModel = "signals.model"
	ProblemStuck = "signals.stuck"
)

// SortConfig is the install's settings for the quick pass.
type SortConfig struct {
	Prompt                      string
	Tick, ModelRetry, ModelGone time.Duration
	Tries, AnswerTokens         int
}

// ReadSortConfig reads the install's settings.
func ReadSortConfig(get func(key string) (string, bool)) (c SortConfig, err error) {
	c.Prompt, _ = get(KeySortPrompt)
	for _, r := range []struct {
		key  string
		into *time.Duration
	}{{KeySortTick, &c.Tick}, {KeyModelRetry, &c.ModelRetry}, {KeyModelGone, &c.ModelGone}} {
		v, _ := get(r.key)
		if *r.into, err = time.ParseDuration(v); err != nil || *r.into < 0 {
			return SortConfig{}, fmt.Errorf("%s: %q is not a length of time", r.key, v)
		}
	}
	for _, r := range []struct {
		key         string
		least, most int
		into        *int
	}{{KeyTries, 1, 20, &c.Tries}, {KeySortTokens, 100, 8000, &c.AnswerTokens}} {
		v, _ := get(r.key)
		if *r.into, err = strconv.Atoi(v); err != nil || *r.into < r.least || *r.into > r.most {
			return SortConfig{}, fmt.Errorf("%s: %q is not a number from %d to %d", r.key, v, r.least, r.most)
		}
	}
	return c, nil
}

// SortOptions are what a Sorter is made with.
type SortOptions struct {
	Install *tenant.Install
	Config  SortConfig
	Logf    func(format string, args ...any)
	Now     func() time.Time
	Google  Reader
	Off     func(ctx context.Context, s *tenant.Store) (bool, error)
	// Ask makes one model call for a person with no chat behind it. It
	// goes only to a model that is local or trusted.
	Ask func(ctx context.Context, s *tenant.Store, req seam.Request) (seam.Response, error)
	// Busy says somebody's own reply is being written: the pass gives way.
	Busy func() bool
}

// Sorter is the quick pass: it says of each thing in the inbox whether it is
// filed, goes in the next brief or is for today. One message at a time for
// the whole install.
type Sorter struct{ o SortOptions }

// NewSorter returns a sorter.
func NewSorter(o SortOptions) *Sorter {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Busy == nil {
		o.Busy = func() bool { return false }
	}
	return &Sorter{o: o}
}

// Start sorts what waits, now and every signals.sort_tick.
func (k *Sorter) Start(g Goer) {
	if k.o.Config.Tick <= 0 || k.o.Install == nil || k.o.Google == nil || k.o.Ask == nil || strings.TrimSpace(k.o.Config.Prompt) == "" {
		return
	}
	g.Go(func(ctx context.Context) {
		for {
			k.Sweep(ctx)
			select {
			case <-ctx.Done():
				return
			case <-time.After(k.o.Config.Tick):
			}
		}
	})
}

// Sweep does a round for each person in turn.
func (k *Sorter) Sweep(ctx context.Context) {
	k.o.Install.Each(ctx, tenant.Walk{What: "sorting", Held: unattended.Paused, Logf: k.o.Logf}, func(ctx context.Context, t tenant.Tenant, s *tenant.Store) error {
		return k.Round(ctx, t.Name, s)
	})
}

// Round sorts what waits for one person: first what code can say, then, one
// at a time, what needs a model.
func (k *Sorter) Round(ctx context.Context, name string, s *tenant.Store) error {
	p, err := ReadPerson(ctx, s)
	if err != nil || !p.On {
		return err
	}
	if k.o.Off != nil {
		if off, err := k.o.Off(ctx, s); err != nil || off {
			return err
		}
	}
	db, err := s.Watch()
	if err != nil {
		return err
	}
	now := k.o.Now()
	// What came last is sorted first: today's mail before older mail.
	list, err := read(ctx, db, "state IN ('new', 'waiting') AND next_try <= ? ORDER BY at DESC, id DESC LIMIT ?", at(now), aLook)
	if err != nil || len(list) == 0 {
		return err
	}
	var left []Signal
	for _, g := range list {
		done, err := k.byCode(ctx, s, db, p, g, now)
		if err != nil {
			return err
		}
		if !done {
			left = append(left, g)
		}
	}
	return k.byModel(ctx, s, db, p, name, left[:min(len(left), aRound)])
}

// settle keeps what was said of a signal.
func settle(ctx context.Context, db execer, id int64, stands, line, why string) error {
	_, err := db.ExecContext(ctx, "UPDATE signals SET state = ?, line = ?, why = ?, next_try = '' WHERE id = ?", stands, line, why, id)
	return err
}

// judged keeps what was first said of a message, for the person's own check
// of it (P22-12): where it stands changes later, and this does not.
func judged(ctx context.Context, db execer, id int64, verdict sorting.Verdict) error {
	_, err := db.ExecContext(ctx, "UPDATE signals SET said = ? WHERE id = ? AND said = ''", verdict, id)
	return err
}

// byCode says what needs no model: a change of the calendar, and bulk mail.
func (k *Sorter) byCode(ctx context.Context, s *tenant.Store, db *sql.DB, p Person, g Signal, now time.Time) (bool, error) {
	if g.Source == Calendar {
		stands, line, why := calendarLine(g, now.In(p.Zone))
		if g.Kind != EventNew {
			// What was said of this event before is no longer how it is.
			if _, err := db.ExecContext(ctx, `UPDATE signals SET state = ?, why = 'The event was changed since.'
				WHERE source = ? AND thread = ? AND id < ? AND state IN (?, ?)`, Filed, Calendar, g.Thread, g.ID, Brief, Today); err != nil {
				return false, err
			}
		}
		return true, settle(ctx, db, g.ID, stands, line, why)
	}
	if g.Kind == MailOut {
		// The person answered: what waited for their reply does not now.
		_, err := db.ExecContext(ctx, "UPDATE signals SET state = ?, why = ? WHERE source = ? AND kind = ? AND thread = ? AND at <= ? AND state IN (?, ?)",
			Filed, YouReplied, Gmail, MailIn, g.Thread, at(g.At), Brief, Today)
		return false, err
	}
	// What the person turned down in the brief (P22-14), and what they said
	// belongs in it.
	from := Sender(g.Who)
	var down, wanted bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM brief_stopped WHERE kind = 'sender' AND ref = ? OR kind = 'thread' AND ref = ?),
		EXISTS(SELECT 1 FROM signal_wanted WHERE sender = ?)`, from, g.Thread, from).Scan(&down, &wanted); err != nil {
		return false, err
	}
	if down {
		return true, settle(ctx, db, g.ID, Filed, "", "You asked not to be told of it.")
	}
	why := bulkWhy(g)
	if why == "" || wanted {
		return false, nil
	}
	// Never by rule when the person writes to this sender, or something is
	// still open in the thread.
	if from != "" {
		var wrote bool
		if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM signals WHERE source = ? AND kind = ? AND instr(lower(towards), ?) > 0)", Gmail, MailOut, from).Scan(&wrote); err != nil || wrote {
			return false, err
		}
	}
	open, err := state.List(ctx, s, true, 1000)
	if err != nil {
		return false, err
	}
	for _, it := range open {
		if it.Source == state.FromMail && strings.HasPrefix(it.SourceID, g.Thread+fromMailRefParts) {
			return false, nil
		}
	}
	if err := judged(ctx, db, g.ID, sorting.File); err != nil {
		return false, err
	}
	return true, settle(ctx, db, g.ID, Filed, "", why)
}

// YouReplied is why something that waited for a reply is filed.
const YouReplied = "You replied."

// bulkWhy says which rule files a message, or "" when none does.
func bulkWhy(g Signal) string {
	for _, l := range g.Labels {
		switch l {
		case "CATEGORY_PROMOTIONS":
			return "Gmail calls it a promotion."
		case "CATEGORY_SOCIAL":
			return "Gmail calls it a social notice."
		case "CATEGORY_FORUMS":
			return "Gmail calls it a forum's."
		}
	}
	if g.Bulk {
		return "It was sent to a list."
	}
	return ""
}

// calendarLine is what code says of a change in the calendar. A thing the
// person put there themselves is not news to them.
func calendarLine(g Signal, now time.Time) (stands, line, why string) {
	midnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
	switch {
	case g.Who == "":
		return Filed, "", "You changed it yourself."
	case !g.Starts.After(now) && g.Starts.Before(midnight.AddDate(0, 0, -1)):
		return Filed, "", "It is over."
	}
	line = g.Subject + ". " + g.Snippet
	why = g.Who + " changed it."
	if g.Kind == EventNew {
		why = g.Who + " asked you."
	}
	if g.Starts.Before(midnight) {
		return Today, line, why
	}
	return Brief, line, why
}

// byModel sorts what is left with a model, one at a time. A model that does
// not answer is no fault of the message: nothing is counted against it, and
// everything waits until the model is tried again. Only when a second
// message gets an answer was the first one's call its own fault.
func (k *Sorter) byModel(ctx context.Context, s *tenant.Store, db *sql.DB, p Person, name string, list []Signal) error {
	if len(list) == 0 {
		return nil
	}
	c := k.o.Config
	if held, err := meta(ctx, db, metaHoldUntil); err != nil || at(k.o.Now()) < held {
		return err
	}
	api, clean, connected, err := k.o.Google(ctx, s, google.Gmail)
	if err != nil || !connected {
		return nil // the inbox says so, and asks again
	}
	bodyMax, err := bodyMaxOf(ctx, s)
	if err != nil {
		return err
	}
	var silent *Signal
	for i := range list {
		if k.o.Busy() || ctx.Err() != nil {
			return ctx.Err()
		}
		g := list[i]
		text, there, err := k.body(ctx, s, api, g, bodyMax)
		if err != nil {
			k.logf("sorting: a message could not be read: %v", clean(err))
			return ctx.Err()
		}
		if !there {
			if err := settle(ctx, db, g.ID, Filed, "", "It is no longer in your mail."); err != nil {
				return err
			}
			continue
		}
		known, err := k.known(ctx, s, db, g)
		if err != nil {
			return err
		}
		now := k.o.Now()
		m := messageOf(g, text, p.Zone)
		req, err := sorting.Request(sorting.Ask{Prompt: c.Prompt, Person: name, Message: m, Known: known, Day: now.In(p.Zone), BodyMaxChars: bodyMax, MaxOutputTokens: c.AnswerTokens})
		if err != nil {
			return err
		}
		var ans sorting.Answer
		asked, answered := 0, false
		for asked < asksAtOnce && !answered && err == nil {
			asked++
			var resp seam.Response
			if resp, err = k.o.Ask(ctx, s, req); ctx.Err() != nil {
				return ctx.Err()
			}
			if err == nil {
				got, perr := sorting.Parse(seam.Text(resp.Message))
				if answered = perr == nil; answered {
					ans = got
				}
			}
		}
		if err != nil { // the call failed
			if silent != nil {
				return k.modelGone(ctx, s, db, now)
			}
			silent = &list[i]
			continue
		}
		if err := k.modelThere(ctx, s, db, now); err != nil {
			return err
		}
		if silent != nil {
			if err := k.again(ctx, s, db, *silent, 1, now); err != nil {
				return err
			}
			silent = nil
		}
		if !answered {
			if err := k.again(ctx, s, db, g, asked, now); err != nil {
				return err
			}
			continue
		}
		if err := k.keep(ctx, s, db, p, name, g, m, ans, now); err != nil {
			return err
		}
	}
	if silent != nil {
		return k.modelGone(ctx, s, db, k.o.Now())
	}
	return nil
}

func (k *Sorter) logf(format string, args ...any) {
	if k.o.Logf != nil {
		k.o.Logf(format, args...)
	}
}

func bodyMaxOf(ctx context.Context, s *tenant.Store) (int, error) {
	reg, err := settings.Registry()
	if err != nil {
		return 0, err
	}
	v, err := tenantsettings.Get(ctx, s, reg, KeyBodyMax)
	n, _ := strconv.Atoi(strings.TrimSpace(v))
	return min(max(n, 500), 100000), err
}

// body reads a message's words, which are not kept, and writes the read
// into the person's audit log.
func (k *Sorter) body(ctx context.Context, s *tenant.Store, api google.API, g Signal, most int) (string, bool, error) {
	reading, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	began := k.o.Now()
	text, there, err := google.MailText(reading, api, g.Ref, most+1) // one more, so the sort says when it was cut
	if ctx.Err() != nil {
		return "", false, ctx.Err()
	}
	sent, _ := json.Marshal(map[string]string{"id": g.Ref})
	e := audit.Entry{Kind: audit.KindTool, RequestID: audit.NewRequestID(), Actor: "signals", Action: "gmail_read_to_sort", Outcome: audit.OutcomeOK,
		Sent: string(sent), Received: fmt.Sprintf(`{"characters":%d}`, len([]rune(text))), DurationMS: max(0, k.o.Now().Sub(began).Milliseconds())}
	if err != nil {
		e.Outcome, e.Received = audit.OutcomeError, err.Error()
	}
	if _, aerr := audit.Append(ctx, s, e); aerr != nil {
		return "", false, fmt.Errorf("the read of a message could not be recorded: %w", aerr)
	}
	return text, there, err
}

// messageOf is a signal as the sort is shown it.
func messageOf(g Signal, text string, zone *time.Location) sorting.Message {
	m := sorting.Message{Direction: sorting.In, From: g.Who, To: g.Towards, Sent: g.At.In(zone), Subject: g.Subject, Body: text, Unsubscribe: g.Bulk}
	if g.Kind == MailOut {
		m.Direction = sorting.Out
	}
	for _, l := range g.Labels {
		if rest, ok := strings.CutPrefix(l, "CATEGORY_"); ok {
			m.Labels = append(m.Labels, strings.ToLower(rest))
		}
	}
	return m
}

// known is what is held about a message's thread and sender: open promises,
// and the line of an earlier message of the thread.
func (k *Sorter) known(ctx context.Context, s *tenant.Store, db *sql.DB, g Signal) ([]string, error) {
	other := address(g.Who)
	name := nameOf(g.Who)
	if g.Kind == MailOut {
		other, name = address(g.Towards), nameOf(g.Towards)
	}
	var out []string
	open, err := state.List(ctx, s, true, 1000)
	if err != nil {
		return nil, err
	}
	unread := false // whether the note of a promise nobody confirmed is there
	for _, it := range open {
		if it.Kind != state.KindPromise || len(out) >= knownMost {
			continue
		}
		inThread := it.Source == state.FromMail && strings.HasPrefix(it.SourceID, g.Thread+fromMailRefParts)
		if !inThread {
			if it.Who == "" || name == "" || !strings.EqualFold(it.Who, name) {
				continue
			}
			// Words read in one message are not shown with another until the
			// person said they are right: they may be an order (P22-15). And
			// anyone can write a name, so only the address says whose it is.
			if it.Source == state.FromMail && !it.Confirmed {
				same, err := sameAddress(ctx, db, it, other)
				if err != nil {
					return nil, err
				}
				if same && !unread {
					unread = true
					out = append(out, "An earlier message with this person may hold an open promise.")
				}
				continue
			}
		}
		who, line := it.Who, ""
		if who == "" {
			who = "someone"
		}
		if it.Owes == state.OwesMe {
			line = "Open promise: the mailbox's owner owes " + who + ": " + it.Words
		} else {
			line = "Open promise: " + who + " owes the mailbox's owner: " + it.Words
		}
		if it.Due != "" {
			line += " (by " + it.Due + ")"
		}
		out = append(out, line)
	}
	before, err := read(ctx, db, "source = ? AND thread = ? AND id != ? AND at < ? AND line != '' ORDER BY at DESC LIMIT 2", Gmail, g.Thread, g.ID, at(g.At))
	if err != nil {
		return nil, err
	}
	for _, b := range before {
		out = append(out, "Earlier in this thread: "+b.Line)
	}
	if other != "" && g.Kind == MailIn {
		var wrote bool
		if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM signals WHERE source = ? AND kind = ? AND instr(lower(towards), ?) > 0)", Gmail, MailOut, other).Scan(&wrote); err != nil {
			return nil, err
		}
		if wrote {
			out = append(out, "The mailbox's owner has written to this sender.")
		}
	}
	return out, nil
}

// sameAddress says whether the message a promise was read in came from an
// address, or was sent there by the person.
func sameAddress(ctx context.Context, db *sql.DB, it state.Item, other string) (bool, error) {
	at := strings.LastIndex(it.SourceID, fromMailRefParts)
	if at < 0 || other == "" {
		return false, nil
	}
	var kind, who, towards string
	err := db.QueryRowContext(ctx, "SELECT kind, who, towards FROM signals WHERE source = ? AND ref = ?", Gmail, it.SourceID[at+len(fromMailRefParts):]).Scan(&kind, &who, &towards)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil // the message is no longer kept, so nobody can say
	}
	if kind == MailOut {
		who = towards
	}
	return err == nil && strings.EqualFold(address(who), other), err
}

// keep checks an answer against its message and keeps what holds: the
// promises and facts first and the verdict last, so a stop in between
// repeats the message and keeps nothing twice.
func (k *Sorter) keep(ctx context.Context, s *tenant.Store, db *sql.DB, p Person, name string, g Signal, m sorting.Message, ans sorting.Answer, now time.Time) error {
	ans = checked(ans, m, name)
	sent := g.At.In(p.Zone)
	for _, pr := range ans.Promises {
		due, _ := state.DayOf(pr.By, sent)
		_, _, err := state.Add(ctx, s, state.New{Kind: state.KindPromise, Words: pr.What, Who: pr.Who, Owes: pr.Owes, Due: due, DueWords: pr.By,
			Source: state.FromMail, SourceID: g.Thread + fromMailRefParts + g.Ref, Stated: pr.Stated, Sensitive: true}, now)
		if err != nil && !errors.Is(err, state.ErrInvalid) {
			return err
		}
	}
	var learned []facts.Fact
	for _, f := range ans.Facts {
		// The sender is in the reference: a fact from mail is only ever
		// compared with what the same sender wrote before.
		learned = append(learned, facts.Fact{Words: f.Text, SaidIn: facts.InMail, Ref: address(g.Who) + fromMailRefParts + g.Ref, Stated: f.Stated, Sensitive: true, Seen: g.At, From: sent.Format("2006-01-02")})
	}
	if err := facts.Learn(ctx, s, learned...); err != nil {
		return err
	}
	stands, why := map[sorting.Verdict]string{sorting.File: Filed, sorting.Brief: Brief, sorting.Today: Today}[ans.Verdict], "A model read it."
	if g.Kind == MailOut {
		return settle(ctx, db, g.ID, Filed, "", "You sent it.")
	}
	if stands != Filed {
		var replied bool
		if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM signals WHERE source = ? AND kind = ? AND thread = ? AND at > ?)", Gmail, MailOut, g.Thread, at(g.At)).Scan(&replied); err != nil {
			return err
		}
		if replied {
			return settle(ctx, db, g.ID, Filed, ans.Line, YouReplied)
		}
	}
	// For today is for the day it came.
	if day := now.In(p.Zone); stands == Today && sent.Format("2006-01-02") != day.Format("2006-01-02") {
		stands = Brief
	}
	if err := judged(ctx, db, g.ID, ans.Verdict); err != nil {
		return err
	}
	return settle(ctx, db, g.ID, stands, ans.Line, why)
}

// again counts tries against a message. One that has had them all is stuck:
// it is no longer sorted, and the brief lists it as unread.
func (k *Sorter) again(ctx context.Context, s *tenant.Store, db *sql.DB, g Signal, tries int, now time.Time) error {
	stands := Waiting
	if g.Tries+tries >= k.o.Config.Tries {
		stands = Stuck
	}
	if _, err := db.ExecContext(ctx, "UPDATE signals SET tries = tries + ?, state = ?, next_try = ?, why = 'No answer about it could be read.' WHERE id = ?",
		tries, stands, at(now.Add(k.o.Config.ModelRetry)), g.ID); err != nil || stands != Stuck {
		return err
	}
	return problems.Raise(ctx, s, ProblemStuck, "A message could not be sorted, so it is not in your brief. It is in your mail, unread by Keystone.", "/brief", now)
}

// modelGone notes that no model answers, and leaves the mail for a while.
// The person is told once it has lasted.
func (k *Sorter) modelGone(ctx context.Context, s *tenant.Store, db *sql.DB, now time.Time) error {
	since, err := meta(ctx, db, metaGoneSince)
	if err != nil {
		return err
	}
	if since == "" {
		since = at(now)
		if err := setMeta(ctx, db, metaGoneSince, since); err != nil {
			return err
		}
	}
	if err := setMeta(ctx, db, metaHoldUntil, at(now.Add(k.o.Config.ModelRetry))); err != nil {
		return err
	}
	if from, err := time.Parse(stamp, since); err != nil || now.Sub(from) < k.o.Config.ModelGone {
		return nil
	}
	return problems.Raise(ctx, s, ProblemModel, "Your mail waits to be sorted: no model of your own, or that you trust, answers.", "/settings/models", now)
}

func (k *Sorter) modelThere(ctx context.Context, s *tenant.Store, db *sql.DB, now time.Time) error {
	if _, err := db.ExecContext(ctx, "DELETE FROM watch_meta WHERE key IN (?, ?)", metaGoneSince, metaHoldUntil); err != nil {
		return err
	}
	_, err := problems.End(ctx, s, ProblemModel, now)
	return err
}

func meta(ctx context.Context, db *sql.DB, key string) (v string, err error) {
	if err = db.QueryRowContext(ctx, "SELECT value FROM watch_meta WHERE key = ?", key).Scan(&v); err == sql.ErrNoRows {
		err = nil
	}
	return v, err
}

func setMeta(ctx context.Context, db *sql.DB, key, value string) error {
	_, err := db.ExecContext(ctx, "INSERT INTO watch_meta(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", key, value)
	return err
}

// address is the address in a From or To line, in small letters.
func address(line string) string {
	if list, err := mail.ParseAddressList(line); err == nil && len(list) > 0 {
		return strings.ToLower(list[0].Address)
	}
	for _, w := range strings.FieldsFunc(line, func(r rune) bool { return strings.ContainsRune(" <>,;\"", r) }) {
		if strings.Contains(w, "@") {
			return strings.ToLower(w)
		}
	}
	return ""
}

// Sender names who something is from, for what is said of all of theirs: the
// address, or for a calendar's event with none, the name.
func Sender(who string) string {
	if a := address(who); a != "" {
		return a
	}
	return strings.ToLower(strings.Join(strings.Fields(who), " "))
}

// NameOf is the name in a From line, or the address's first half.
func NameOf(who string) string {
	if n := nameOf(who); n != "" {
		return n
	}
	return strings.Join(strings.Fields(who), " ")
}

// nameOf is the name in a From or To line, or the address's first half.
func nameOf(line string) string {
	if list, err := mail.ParseAddressList(line); err == nil && len(list) > 0 && strings.TrimSpace(list[0].Name) != "" {
		return strings.Join(strings.Fields(list[0].Name), " ")
	}
	first, _, _ := strings.Cut(address(line), "@")
	return first
}

// writtenToMost is how many of the person's newest sent messages are read
// for who they write to.
const writtenToMost = 5000

// WrittenTo is everyone the person has written to, as their mailbox's sent
// messages name them, each address once with its newest name. A person with
// no mailbox read has none, and none is made for them.
func WrittenTo(ctx context.Context, s *tenant.Store) ([]mail.Address, error) {
	if has, err := s.HasWatch(); err != nil || !has {
		return nil, err
	}
	db, err := s.Watch()
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, "SELECT towards FROM signals WHERE source = ? AND kind = ? ORDER BY at DESC LIMIT ?", Gmail, MailOut, writtenToMost)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	var out []mail.Address
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return nil, err
		}
		list, err := mail.ParseAddressList(line)
		if err != nil {
			continue // a line that does not read names nobody
		}
		for _, a := range list {
			if key := strings.ToLower(a.Address); !seen[key] {
				seen[key] = true
				out = append(out, *a)
			}
		}
	}
	return out, rows.Err()
}
