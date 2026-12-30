package brief

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"keystone/internal/api"
	"keystone/internal/signals"
	"keystone/internal/sorting"
	"keystone/internal/state"
)

// Reply answers GET brief.
type Reply struct {
	// Today is the day on the person's own clock.
	Today string `json:"today"`
	// Brief is the day's that was asked for. Absent when none was written.
	Brief *Brief `json:"brief,omitempty"`
	// Days are the days that have one, the newest first.
	Days []string `json:"days"`
	// On is the person's brief.on, and Time their brief.time, HH:MM.
	On   bool   `json:"on"`
	Time string `json:"time"`
	// Sources are the mail and calendar it is written from, and Unsorted how
	// many messages wait to be sorted.
	Sources  []signals.Source `json:"sources"`
	Unsorted int              `json:"unsorted"`
}

// LeftOut is one message that is in no brief.
type LeftOut struct {
	ID      int64     `json:"id"`
	Who     string    `json:"who"`
	Subject string    `json:"subject"`
	At      time.Time `json:"at"`
	// Why is what filed it, in words. Unsorted says nothing has read it yet.
	Why      string `json:"why,omitempty"`
	Unsorted bool   `json:"unsorted,omitempty"`
	Link     string `json:"link"`
}

// LeftReply answers GET brief/left.
type LeftReply struct {
	// Since is how far back the list goes.
	Since time.Time `json:"since"`
	Left  []LeftOut `json:"left"`
}

// CheckItem is one sorted message for the person to judge.
type CheckItem struct {
	ID      int64     `json:"id"`
	Who     string    `json:"who"`
	Subject string    `json:"subject"`
	At      time.Time `json:"at"`
	// Said is where Keystone put it: file for left out, brief or today.
	Said string `json:"said"`
	// Words are the line it wrote, or why it was left out.
	Words string `json:"words,omitempty"`
	// Mark is where the person says it belongs, empty until they do.
	Mark string `json:"mark,omitempty"`
	Link string `json:"link"`
}

// CheckReply answers GET brief/check and every change of it.
type CheckReply struct {
	signals.Marks
	// Needed is how many are marked before Passes says anything.
	Needed int  `json:"needed"`
	Passes bool `json:"passes"`
	// Messages are the ones still to be marked, then the marked ones.
	Messages []CheckItem `json:"messages"`
	Use      Use         `json:"use"`
}

// CheckBody is what POST brief/check/{message} takes.
type CheckBody struct {
	// Verdict is file, brief or today, or empty to take a mark back.
	Verdict string `json:"verdict"`
}

// AskBody is what POST brief/ask takes: one line of a brief.
type AskBody struct {
	Day  string `json:"day"`
	Kind string `json:"kind"`
	Ref  string `json:"ref"`
}

// AskReply answers it with the chat that was opened.
type AskReply struct {
	ChatID string `json:"chat_id"`
}

// TapBody is what POST brief/tap takes.
type TapBody struct {
	Day  string `json:"day"`
	Kind string `json:"kind"`
	Ref  string `json:"ref"`
	// Tap is done, dismissed or stopped, or empty to take it back.
	Tap string `json:"tap"`
	// What says what stopped stops: thread, sender or kind, as the line's
	// can lists, or empty for the thing itself.
	What string `json:"what,omitempty"`
}

// StoppedReply answers GET brief/stopped.
type StoppedReply struct {
	Stopped []Stopped `json:"stopped"`
}

// StateReply answers GET state.
type StateReply struct {
	Today string `json:"today"`
	// Open are the open goals and promises, by day, those with none last.
	Open []state.Item `json:"open"`
	// Closed are the newest that were done or dropped.
	Closed []state.Item `json:"closed"`
}

// NewItem is what POST state takes.
type NewItem struct {
	// Kind is goal or promise.
	Kind  string `json:"kind"`
	Words string `json:"words"`
	Who   string `json:"who,omitempty"`
	// Owes is me when the person owes a promise, and them when it is owed to
	// them.
	Owes string `json:"owes,omitempty"`
	// Due is the day, YYYY-MM-DD.
	Due string `json:"due,omitempty"`
}

const (
	mostDays   = 60
	mostOpen   = 1000
	mostClosed = 50
	// leftFor is how far back the list of what was left out goes.
	leftFor  = 3 * 24 * time.Hour
	mostLeft = 300
)

// Routes returns the brief's routes and those of the list behind it.
func (k *Keeper) Routes() []api.Route {
	const base, list = api.Prefix + "brief", api.Prefix + "state"
	return []api.Route{
		{Method: "GET", Path: base, Handle: k.read, Reply: Reply{},
			Query:   []api.Param{{Name: "day", Description: "YYYY-MM-DD. Empty is today."}},
			Summary: "The signed-in person's morning brief for a day: today and tomorrow on their calendar, what is overdue or due, what came in, what waits for their word, and what went wrong. Gathered by code, and put in order by a local or trusted model when one answered."},
		{Method: "POST", Path: base, Handle: k.writeNow, Reply: Reply{},
			Summary: "Writes today's brief now, or writes it again. What was pressed on a line stays. No notice is sent."},
		{Method: "POST", Path: base + "/tap", Handle: k.tap, Body: TapBody{}, Reply: Reply{},
			Summary: "Marks a line done, dismissed or stopped, or takes that back with an empty tap. Done closes the goal or promise behind it. Stopped keeps it out of later briefs. Answers with the day's brief."},
		{Method: "POST", Path: base + "/ask", Handle: k.ask, Body: AskBody{}, Reply: AskReply{},
			Summary: "Opens a chat that begins with a line of a brief, and with its message when it came by mail. Only a local or trusted model answers in it."},
		{Method: "GET", Path: base + "/left", Handle: k.left, Reply: LeftReply{},
			Summary: "The mail of the last three days that is in no brief: who from, about what, and why."},
		{Method: "POST", Path: base + "/left/{message}/want", Handle: k.want, Reply: Reply{},
			Summary: "Puts a message that was left out in the brief, and keeps rules from filing its sender. Answers with today's brief."},
		{Method: "GET", Path: base + "/check", Handle: k.check, Reply: CheckReply{},
			Summary: "Fifty of the person's sorted messages to judge, what the marks so far add up to, and how the last fourteen days' briefs were used."},
		{Method: "POST", Path: base + "/check/{message}", Handle: k.mark, Body: CheckBody{}, Reply: CheckReply{},
			Summary: "Says where a sorted message belongs. It changes nothing about the message."},
		{Method: "DELETE", Path: base + "/check", Handle: k.uncheck, Reply: CheckReply{},
			Summary: "Takes every mark away, to judge again after a change of the model or the prompt."},
		{Method: "GET", Path: base + "/stopped", Handle: k.stopped, Reply: StoppedReply{},
			Summary: "What the person asked not to be told of again."},
		{Method: "DELETE", Path: base + "/stopped/{about}/{ref}", Handle: k.resume,
			Summary: "Lets something stopped be in the brief again. Answers 204."},
		{Method: "GET", Path: list, Handle: k.state, Reply: StateReply{},
			Summary: "What Keystone thinks the person is working toward, and what was promised by them or to them, with where each came from and whether they have confirmed it."},
		{Method: "POST", Path: list, Handle: k.add, Body: NewItem{}, Reply: state.Item{},
			Summary: "Adds a goal or a promise (201)."},
		{Method: "PATCH", Path: list + "/{item}", Handle: k.change, Body: state.Change{}, Reply: state.Item{},
			Summary: "Corrects a goal or promise, confirms it, or marks it done, dropped or open. One that is dropped stays on record, so it is not raised again."},
	}
}

func (k *Keeper) answer(w http.ResponseWriter, r *http.Request, c api.Call, err error) {
	switch {
	case errors.Is(err, state.ErrNotFound), errors.Is(err, errNoBrief), errors.Is(err, signals.ErrNotFound):
		api.Error(w, r, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, state.ErrInvalid):
		api.Error(w, r, http.StatusBadRequest, "invalid", err.Error())
	default:
		k.logf("%s brief for tenant %s: %v", c.RequestID, c.Store.TenantID(), err)
		api.Error(w, r, http.StatusInternalServerError, "failed", "the call failed")
	}
}

func (k *Keeper) reply(w http.ResponseWriter, r *http.Request, c api.Call, p Person, d string) {
	out := Reply{Today: k.o.Now().In(p.Zone).Format(day), On: p.On, Time: p.at(k.o.Now().In(p.Zone)).Format("15:04")}
	if d == "" {
		d = out.Today
	}
	b, ok, err := Read(r.Context(), c.Store, d)
	if err == nil {
		out.Days, err = Days(r.Context(), c.Store, mostDays)
	}
	if err == nil {
		out.Sources, out.Unsorted, err = signals.Standing(r.Context(), c.Store)
	}
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	if ok {
		out.Brief = &b
	}
	api.WriteJSON(w, http.StatusOK, out)
}

func (k *Keeper) read(w http.ResponseWriter, r *http.Request, c api.Call) {
	d := r.URL.Query().Get("day")
	if _, err := time.Parse(day, d); d != "" && err != nil {
		api.Error(w, r, http.StatusBadRequest, "invalid", "day is a day, YYYY-MM-DD")
		return
	}
	p, err := ReadPerson(r.Context(), c.Store)
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	k.reply(w, r, c, p, d)
}

func (k *Keeper) writeNow(w http.ResponseWriter, r *http.Request, c api.Call) {
	p, err := ReadPerson(r.Context(), c.Store)
	if err == nil {
		_, err = k.Write(r.Context(), c.Store, p)
	}
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	k.reply(w, r, c, p, "")
}

func (k *Keeper) tap(w http.ResponseWriter, r *http.Request, c api.Call) {
	var in TapBody
	if !api.ReadJSON(w, r, &in) {
		return
	}
	switch in.Tap {
	case TapDone, TapDismissed, TapStopped, TapUndo:
	default:
		api.Error(w, r, http.StatusBadRequest, "invalid", "tap is done, dismissed, stopped or empty")
		return
	}
	switch in.What {
	case "", "event", "thread", "sender", "kind":
	default:
		api.Error(w, r, http.StatusBadRequest, "invalid", "what is thread, sender, kind or empty")
		return
	}
	p, err := ReadPerson(r.Context(), c.Store)
	if err == nil {
		err = Tap(r.Context(), c.Store, in.Day, in.Kind, in.Ref, in.Tap, in.What, k.o.Now())
	}
	if err == nil && in.Kind == KindNews && in.Tap == TapDismissed {
		_, err = turnDown(r.Context(), c.Store, p, in.Ref, k.o.Now())
	}
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	k.reply(w, r, c, p, in.Day)
}

func (k *Keeper) left(w http.ResponseWriter, r *http.Request, c api.Call) {
	out := LeftReply{Since: k.o.Now().Add(-leftFor).UTC().Truncate(time.Second), Left: []LeftOut{}}
	list, err := signals.FiledSince(r.Context(), c.Store, out.Since, mostLeft)
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	for _, g := range list {
		x := LeftOut{ID: g.ID, Who: signals.NameOf(g.Who), Subject: g.Subject, At: g.At, Why: g.Why, Link: mailLink + url.PathEscape(g.Ref), Unsorted: g.State != signals.Filed}
		if x.Unsorted {
			x.Why = ""
		}
		out.Left = append(out.Left, x)
	}
	api.WriteJSON(w, http.StatusOK, out)
}

func (k *Keeper) want(w http.ResponseWriter, r *http.Request, c api.Call) {
	id, _ := strconv.ParseInt(r.PathValue("message"), 10, 64)
	p, err := ReadPerson(r.Context(), c.Store)
	if err == nil {
		_, err = signals.Want(r.Context(), c.Store, id, k.o.Now())
	}
	if err == nil {
		// It goes into today's brief when there is one, else into the next.
		var has bool
		if has, err = written(r.Context(), c.Store, k.o.Now().In(p.Zone).Format(day)); err == nil && has {
			_, err = k.Write(r.Context(), c.Store, p)
		}
	}
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	k.reply(w, r, c, p, "")
}

// ask opens a chat about one line. The chat is held to models that may read
// what is in it, and marked as holding what somebody else wrote.
func (k *Keeper) ask(w http.ResponseWriter, r *http.Request, c api.Call) {
	var in AskBody
	if !api.ReadJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	b, ok, err := Read(ctx, c.Store, in.Day)
	if err == nil && !ok {
		err = errNoBrief
	}
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	at := slices.IndexFunc(b.Items, func(i Item) bool { return i.Kind == in.Kind && i.Ref == in.Ref })
	if at < 0 || k.o.Open == nil {
		k.answer(w, r, c, errNoBrief)
		return
	}
	it := b.Items[at]
	words, outside, sensitive := "From your brief of "+longDay(in.Day)+": "+it.Line, "it is about something in your mail or calendar", true
	if it.Detail != "" {
		words += " (" + it.Detail + ")"
	}
	switch it.Kind {
	case KindOverdue, KindDue, KindAsk:
		item, err := state.Get(ctx, c.Store, it.Ref)
		if err == nil && item.Source != state.FromMail && item.Source != state.FromCalendar {
			outside, sensitive = "", item.Sensitive
		}
	}
	if message, ok := strings.CutPrefix(it.Link, mailLink); ok && k.o.Letter != nil {
		text, err := k.o.Letter(ctx, c.Store, message)
		if err != nil {
			k.logf("%s brief for tenant %s: the message could not be read for a chat: %v", c.RequestID, c.Store.TenantID(), err)
		} else if text = strings.TrimSpace(text); text != "" {
			words += "\n\nThe message:\n\n> " + strings.ReplaceAll(text, "\n", "\n> ")
		}
	}
	title := it.Line
	if t := []rune(title); len(t) > 60 {
		title = strings.TrimSpace(string(t[:59])) + "…"
	}
	id, err := k.o.Open(ctx, c.Store, title, words, outside, sensitive)
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	api.WriteJSON(w, http.StatusCreated, AskReply{ChatID: id})
}

func (k *Keeper) check(w http.ResponseWriter, r *http.Request, c api.Call) { k.checked(w, r, c, nil) }

func (k *Keeper) mark(w http.ResponseWriter, r *http.Request, c api.Call) {
	var in CheckBody
	if !api.ReadJSON(w, r, &in) {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("message"), 10, 64)
	err := signals.Mark(r.Context(), c.Store, id, sorting.Verdict(in.Verdict), k.o.Now())
	if errors.Is(err, signals.ErrVerdict) {
		api.Error(w, r, http.StatusBadRequest, "invalid", err.Error())
		return
	}
	k.checked(w, r, c, err)
}

func (k *Keeper) uncheck(w http.ResponseWriter, r *http.Request, c api.Call) {
	k.checked(w, r, c, signals.ClearMarks(r.Context(), c.Store))
}

func (k *Keeper) checked(w http.ResponseWriter, r *http.Request, c api.Call, err error) {
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	out := CheckReply{Needed: signals.MarksNeeded, Messages: []CheckItem{}}
	m, list, err := signals.ReadMarks(r.Context(), c.Store)
	var p Person
	if err == nil {
		p, err = ReadPerson(r.Context(), c.Store)
	}
	if err == nil {
		out.Use, err = ReadUse(r.Context(), c.Store, k.o.Now().In(p.Zone))
	}
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	out.Marks, out.Passes = m, passes(m)
	for _, g := range list {
		x := CheckItem{ID: g.ID, Who: signals.NameOf(g.Who), Subject: g.Subject, At: g.At, Said: string(g.Said), Words: g.Line, Mark: string(g.Mark), Link: mailLink + url.PathEscape(g.Ref)}
		if g.Said == sorting.File || x.Words == "" {
			x.Words = g.Why
		}
		out.Messages = append(out.Messages, x)
	}
	api.WriteJSON(w, http.StatusOK, out)
}

func (k *Keeper) stopped(w http.ResponseWriter, r *http.Request, c api.Call) {
	list, err := StoppedList(r.Context(), c.Store)
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, StoppedReply{Stopped: list})
}

func (k *Keeper) resume(w http.ResponseWriter, r *http.Request, c api.Call) {
	if err := Resume(r.Context(), c.Store, r.PathValue("about"), r.PathValue("ref")); err != nil {
		k.answer(w, r, c, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (k *Keeper) state(w http.ResponseWriter, r *http.Request, c api.Call) {
	p, err := ReadPerson(r.Context(), c.Store)
	out := StateReply{Today: k.o.Now().In(p.Zone).Format(day)}
	if err == nil {
		out.Open, err = state.List(r.Context(), c.Store, true, mostOpen)
	}
	if err == nil {
		out.Closed, err = state.List(r.Context(), c.Store, false, mostClosed)
	}
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, out)
}

func (k *Keeper) add(w http.ResponseWriter, r *http.Request, c api.Call) {
	var in NewItem
	if !api.ReadJSON(w, r, &in) {
		return
	}
	it, _, err := state.Add(r.Context(), c.Store, state.New{Kind: in.Kind, Words: in.Words, Who: in.Who, Owes: in.Owes, Due: in.Due,
		Source: state.FromHand, Stated: true, Confirmed: true}, k.o.Now())
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	api.WriteJSON(w, http.StatusCreated, it)
}

func (k *Keeper) change(w http.ResponseWriter, r *http.Request, c api.Call) {
	var in state.Change
	if !api.ReadJSON(w, r, &in) {
		return
	}
	it, err := state.Update(r.Context(), c.Store, r.PathValue("item"), in, k.o.Now())
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, it)
}

// longDay is a day as a person says it: Wednesday, December 2.
func longDay(d string) string {
	t, err := time.Parse(day, d)
	if err != nil {
		return d
	}
	return t.Format("Monday, January 2")
}
