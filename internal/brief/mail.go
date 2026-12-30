package brief

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"keystone/internal/audit"
	"keystone/internal/notify"
	"keystone/internal/seam"
	"keystone/internal/signals"
	"keystone/internal/tenant"
)

// The brief with mail in it (P22-13): what came in, put in order by a local
// or trusted model when one answers in time, and what is told during the
// day (P22-14).

const (
	// mailLink opens one message at Gmail. It is Keystone's own: no link of
	// a message is ever carried into a brief.
	mailLink = "https://mail.google.com/mail/#all/"
	// askAgain is how long a model that did not answer is left alone.
	askAgain = 5 * time.Minute
	// answerTokens is room for a line about each of many things.
	answerTokens = 3000
	// mostLine is the longest line a model may give.
	mostLine = 300
)

// kindWords are what the list of things turned down says for a whole kind.
var kindWords = map[string]string{KindAsk: "Questions about what you promised", KindTomorrow: "Tomorrow's calendar"}

// gatherNews is what came in that the brief has.
func gatherNews(ctx context.Context, s *tenant.Store, today time.Time, stopped map[string]bool) ([]line, error) {
	db, err := s.Watch()
	if err != nil {
		return nil, err
	}
	list, err := signals.ForBrief(ctx, db, today.Format(day))
	if err != nil {
		return nil, err
	}
	var out []line
	for _, g := range list {
		if stopped["sender/"+signals.Sender(g.Who)] || stopped["thread/"+g.Thread] || g.Source == signals.Calendar && stopped["event/"+g.Thread] {
			continue
		}
		l := line{kind: KindNews, ref: strconv.FormatInt(g.ID, 10), words: g.Line, detail: signals.NameOf(g.Who)}
		if first, _, _ := strings.Cut(l.detail, " "); first != "" && strings.Contains(strings.ToLower(l.words), strings.ToLower(first)) {
			l.detail = "" // the line names them
		}
		out = append(out, l)
	}
	return out, nil
}

// gatherNotes is what Keystone turned down by itself since the last brief.
func gatherNotes(ctx context.Context, s *tenant.Store, today time.Time) ([]line, error) {
	db, err := s.Watch()
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, "SELECT kind, ref, line FROM brief_stopped WHERE by_itself = 1 AND told IN ('', ?) ORDER BY stopped_at", today.Format(day))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []line
	for rows.Next() {
		var kind, ref, words string
		if err := rows.Scan(&kind, &ref, &words); err != nil {
			return nil, err
		}
		out = append(out, line{kind: KindNote, ref: kind + "/" + ref, words: words + " is no longer in your brief", detail: "You dismissed it each time."})
	}
	return out, rows.Err()
}

// middle says whether a line may be put in order or left out: the calendar,
// the notes and the problems always stand.
func middle(kind string) bool {
	return kind == KindOverdue || kind == KindDue || kind == KindAsk || kind == KindNews
}

// plan is the order a model gave one day's lines.
type plan struct {
	day   string
	tried time.Time
	ready bool
	given map[string]bool   // what it was shown
	place map[string]int    // where it put each
	words map[string]string // its own line for one
}

// prepare asks a model, ahead of the brief's time, to put the day's lines in
// order. One that does not answer is asked again until the time comes, and
// then the brief is written without it.
func (k *Keeper) prepare(ctx context.Context, s *tenant.Store, p Person, now time.Time) error {
	if k.o.Ask == nil || strings.TrimSpace(k.o.Config.Prompt) == "" {
		return nil
	}
	k.mu.Lock()
	was := k.plans[s.TenantID()]
	k.mu.Unlock()
	d := now.Format(day)
	if was.day == d && (was.ready || now.Sub(was.tried) < askAgain) {
		return nil
	}
	lines, err := k.gather(ctx, s, p, now)
	if err != nil {
		return err
	}
	pl := plan{day: d, tried: now}
	var ask []line
	for _, l := range lines {
		if middle(l.kind) {
			ask = append(ask, l)
		}
	}
	if len(ask) < 2 {
		pl.ready = true // nothing to put in order
	} else {
		asking := ctx
		if k.o.Config.ModelTimeout > 0 {
			var cancel context.CancelFunc
			asking, cancel = context.WithTimeout(ctx, k.o.Config.ModelTimeout)
			defer cancel()
		}
		resp, err := k.o.Ask(asking, s, request(k.o.Config.Prompt, ask, now, p.MaxItems))
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil {
			err = pl.read(seam.Text(resp.Message), ask)
		}
		if err != nil {
			k.logf("brief: tenant %s: no order from a model yet: %v", s.TenantID(), err)
		}
	}
	k.mu.Lock()
	k.plans[s.TenantID()] = pl
	k.mu.Unlock()
	return nil
}

var asWords = map[string]string{KindOverdue: "overdue", KindDue: "due", KindAsk: "a promise to be confirmed", KindNews: "came in"}

// request shows a model the numbered lines. It has no tools.
func request(prompt string, ask []line, now time.Time, most int) seam.Request {
	var b strings.Builder
	fmt.Fprintf(&b, "Today is %s. The brief has room for %d of these.\n\n", now.Format("Monday, January 2, 2006"), most)
	for i, l := range ask {
		fmt.Fprintf(&b, "%d. (%s", i+1, asWords[l.kind])
		if l.at != "" {
			fmt.Fprintf(&b, ", %s", l.at)
		}
		b.WriteString(") " + l.words)
		if l.detail != "" {
			b.WriteString(" [" + l.detail + "]")
		}
		b.WriteString("\n")
	}
	return seam.Request{System: []seam.Block{{Type: seam.BlockText, Text: prompt}},
		Messages:        []seam.Message{{Role: seam.RoleUser, Blocks: []seam.Block{{Type: seam.BlockText, Text: b.String()}}}},
		MaxOutputTokens: answerTokens, NoThinking: true}
}

// read takes a model's answer as the plan. A number it was not given, or one
// twice, refuses the whole of it. Its own words for a line are kept only
// when they hold no link, and no name or number the line did not have.
func (pl *plan) read(answer string, ask []line) error {
	start, end := strings.Index(answer, "{"), strings.LastIndex(answer, "}")
	if start < 0 || end < start {
		return errors.New("the answer holds no JSON object")
	}
	var got struct {
		Items []struct {
			N    int    `json:"n"`
			Line string `json:"line"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(answer[start:end+1]), &got); err != nil {
		return fmt.Errorf("the answer does not read: %w", err)
	}
	if len(got.Items) == 0 {
		return errors.New("the answer keeps nothing")
	}
	given, place, words := map[string]bool{}, map[string]int{}, map[string]string{}
	for _, l := range ask {
		given[l.key()] = true
	}
	for i, g := range got.Items {
		if g.N < 1 || g.N > len(ask) {
			return fmt.Errorf("the answer names %d, which it was not given", g.N)
		}
		l := ask[g.N-1]
		if _, twice := place[l.key()]; twice {
			return fmt.Errorf("the answer names %d twice", g.N)
		}
		place[l.key()] = i
		say := strings.Join(strings.Fields(g.Line), " ")
		if say != "" && len([]rune(say)) <= mostLine && l.kind == KindNews && signals.Bears(say, l.words+"\n"+l.detail) {
			words[l.key()] = say
		}
	}
	pl.given, pl.place, pl.words, pl.ready = given, place, words, true
	return nil
}

// order puts the middle lines in the order a model gave, or in code's own,
// and says which are left out. What is overdue or due is never left out by a
// model, only for want of room. byModel says a model's order was used.
func (k *Keeper) order(tenantID string, now time.Time, lines []line, most int) (out []line, byModel bool) {
	k.mu.Lock()
	pl := k.plans[tenantID]
	k.mu.Unlock()
	byModel = pl.day == now.Format(day) && len(pl.place) > 0
	var before, mid, after []line
	for _, l := range lines {
		switch {
		case middle(l.kind):
			mid = append(mid, l)
		case l.kind == KindToday:
			before = append(before, l)
		default:
			after = append(after, l)
		}
	}
	if byModel {
		// Its order, then what came since, then what is due and it left out.
		ranked := make([][]line, 4)
		slots := map[int]line{}
		last := 0
		for _, l := range mid {
			at, named := pl.place[l.key()]
			switch {
			case named:
				if w := pl.words[l.key()]; w != "" {
					l.words = w
				}
				slots[at] = l
				last = max(last, at)
			case !pl.given[l.key()]:
				ranked[1] = append(ranked[1], l)
			case l.kind == KindOverdue || l.kind == KindDue:
				ranked[2] = append(ranked[2], l)
			default:
				l.left = true
				ranked[3] = append(ranked[3], l)
			}
		}
		for i := 0; i <= last; i++ {
			if l, ok := slots[i]; ok {
				ranked[0] = append(ranked[0], l)
			}
		}
		mid = nil
		for _, r := range ranked {
			mid = append(mid, r...)
		}
	}
	// What the person confirmed and is due has room first. Without that, mail
	// that asks a model to put it first could push it out (P22-15).
	room := make([]bool, len(mid))
	for _, sure := range []bool{true, false} {
		for i, l := range mid {
			if l.sure == sure && !l.left && most > 0 {
				room[i] = true
				most--
			}
		}
	}
	for i := range mid {
		mid[i].left = !room[i]
	}
	return append(append(before, mid...), after...), byModel
}

// dayGoesOn is what happens once the day's brief is written: something for
// today that came since is added to it, with one notice, up to
// brief.today_max a day. Quiet hours hold the notice, not the line.
func (k *Keeper) dayGoesOn(ctx context.Context, s *tenant.Store, p Person, now time.Time) error {
	db, err := s.Watch()
	if err != nil {
		return err
	}
	var fresh, rang int
	d := now.Format(day)
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM signals WHERE state = ? AND told = ''", signals.Today).Scan(&fresh); err != nil || fresh == 0 {
		return err
	}
	if _, err := k.Write(ctx, s, p); err != nil {
		return err
	}
	if err := db.QueryRowContext(ctx, "SELECT count(DISTINCT noticed) FROM signals WHERE noticed LIKE ? || '%'", d).Scan(&rang); err != nil {
		return err
	}
	// What the brief did not take, because it was turned down, rings nobody.
	res, err := db.ExecContext(ctx, "UPDATE signals SET noticed = ? WHERE state = ? AND told = ? AND noticed = ''", now.Format("2006-01-02T15:04:05"), signals.Today, d)
	if err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, "UPDATE signals SET state = ? WHERE state = ? AND told = ''", signals.Brief, signals.Today); err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 && rang < p.TodayMax && k.o.Notify != nil {
		k.o.Notify(s, notify.Event{Kind: notify.KindToday, RequestID: audit.NewRequestID()})
	}
	return nil
}

// newsAbout is what a press on something that came in is about: its thread
// or event, or everything from its sender.
func newsAbout(ctx context.Context, db *sql.DB, ref, words, what string) (about, id, line string, err error) {
	var source, thread, who, subject string
	err = db.QueryRowContext(ctx, "SELECT source, thread, who, subject FROM signals WHERE id = CAST(? AS INTEGER)", ref).Scan(&source, &thread, &who, &subject)
	if errors.Is(err, sql.ErrNoRows) {
		return "problem", ref, words, nil // it is no longer kept: only the line is marked
	}
	switch {
	case what == "sender" && signals.Sender(who) != "":
		return "sender", signals.Sender(who), senderWords(who), err
	case source == signals.Calendar:
		return "event", thread, subject, err
	}
	return "thread", thread, "Mail about: " + subject, err
}

func senderWords(who string) string { return "What " + signals.NameOf(who) + " sends" }

// turnDown stops a sender by itself once enough of their lines were
// dismissed, and says whether it did.
func turnDown(ctx context.Context, s *tenant.Store, p Person, ref string, now time.Time) (bool, error) {
	if p.Dismissals < 1 || p.DismissWindow <= 0 {
		return false, nil
	}
	db, err := s.Watch()
	if err != nil {
		return false, err
	}
	var who string
	err = db.QueryRowContext(ctx, "SELECT who FROM signals WHERE id = CAST(? AS INTEGER)", ref).Scan(&who)
	if errors.Is(err, sql.ErrNoRows) || err == nil && signals.Sender(who) == "" {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	rows, err := db.QueryContext(ctx, `SELECT g.who FROM brief_items i JOIN signals g ON g.id = CAST(i.ref AS INTEGER)
		WHERE i.kind = ? AND i.tap = ? AND i.day >= ?`, KindNews, TapDismissed, now.In(p.Zone).Add(-p.DismissWindow).Format(day))
	if err != nil {
		return false, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var w string
		if err := rows.Scan(&w); err != nil {
			return false, err
		}
		if signals.Sender(w) == signals.Sender(who) {
			n++
		}
	}
	if err := rows.Err(); err != nil || n < p.Dismissals {
		return false, err
	}
	rows.Close()
	// Somebody the person said belongs in the brief is never turned down.
	res, err := db.ExecContext(ctx, `INSERT INTO brief_stopped(kind, ref, line, stopped_at, by_itself) SELECT 'sender', ?1, ?2, ?3, 1
		WHERE NOT EXISTS(SELECT 1 FROM signal_wanted WHERE sender = ?1) ON CONFLICT DO NOTHING`, signals.Sender(who), senderWords(who), now.UTC().Format(stamp))
	if err != nil {
		return false, err
	}
	did, err := res.RowsAffected()
	return did > 0, err
}
