// Package brief writes each person's morning brief (P22-09, sections 1f and
// 1g of docs/plan/SPEC-version-five.md): today and tomorrow on their
// calendar, what is overdue, due or waiting for their word, and what came in
// by mail (P22-13). Code gathers it. A local or trusted model may put the
// middle of it in order, and with none it is written all the same. It sends
// nothing but a notice, and changes nothing the person did not press.
//
// The package also serves the list of goals and promises that
// internal/state keeps. docs/architecture/brief.md describes it.
package brief

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"keystone/internal/audit"
	"keystone/internal/google"
	"keystone/internal/notify"
	"keystone/internal/problems"
	"keystone/internal/seam"
	"keystone/internal/state"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/internal/unattended"
	"keystone/settings"
)

// The settings, in settings/brief.json.
const (
	KeyOn       = "brief.on"
	KeyTime     = "brief.time"
	KeyDueAhead = "brief.due_ahead"
	KeyMaxItems = "brief.max_items"
	KeyTick     = "brief.tick"

	KeyPrompt        = "brief.prompt"
	KeyPrepareBefore = "brief.prepare_before"
	KeyModelTimeout  = "brief.model_timeout"
	KeyDismissTimes  = "brief.dismiss_times"
	KeyDismissWindow = "brief.dismiss_window"
	KeyTodayMax      = "brief.today_max"

	keyTimeZone = "agents.time_zone"
)

// View is the view the brief and its list are (internal/views).
const View = "brief"

// ProblemCalendar is the problem of a calendar the brief could not read.
const ProblemCalendar = "brief.calendar"

// onTime is how long after its time a brief still counts as the one the
// person set, whose notice quiet hours do not stop.
const onTime = time.Hour

// Config is the install's settings.
type Config struct {
	Tick time.Duration
	// Prompt is what a model is told when it puts a brief in order, and
	// ModelTimeout the longest it may take.
	Prompt       string
	ModelTimeout time.Duration
}

// ReadConfig reads the install's settings.
func ReadConfig(get func(key string) (string, bool)) (Config, error) {
	v, _ := get(KeyTick)
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 {
		return Config{}, fmt.Errorf("%s: %q is not a length of time", KeyTick, v)
	}
	c := Config{Tick: d}
	c.Prompt, _ = get(KeyPrompt)
	v, _ = get(KeyModelTimeout)
	if c.ModelTimeout, err = time.ParseDuration(v); err != nil || c.ModelTimeout < 0 {
		return Config{}, fmt.Errorf("%s: %q is not a length of time", KeyModelTimeout, v)
	}
	return c, nil
}

// Goer runs a function in a goroutine that ends when the server stops.
type Goer interface {
	Go(f func(ctx context.Context)) bool
}

// Options are what a Keeper is made with.
type Options struct {
	Install *tenant.Install
	Config  Config
	Logf    func(format string, args ...any)
	Now     func() time.Time
	// Agenda reads a person's calendar from one time to another. connected
	// is false when they have none. Nil reads no calendar.
	Agenda func(ctx context.Context, s *tenant.Store, from, to time.Time) (list []google.Entry, connected bool, err error)
	// Notify sends a notice to the person's phones. Nil sends none.
	Notify notify.Func
	// Off says whether the person does not have a view.
	Off func(ctx context.Context, s *tenant.Store, view string) (bool, error)
	// Ask makes one model call with no chat behind it, to a model that is
	// local or trusted. Nil writes every brief by code alone.
	Ask func(ctx context.Context, s *tenant.Store, req seam.Request) (seam.Response, error)
	// Letter reads the words of one message of the person's mail.
	Letter func(ctx context.Context, s *tenant.Store, id string) (string, error)
	// Open opens a chat that begins with these words, held to models that
	// may read sensitive content when it is said to be. outside is why its
	// words are not the person's own, and empty when they are.
	Open func(ctx context.Context, s *tenant.Store, title, words, outside string, sensitive bool) (chatID string, err error)
}

// Keeper writes the briefs and serves the page.
type Keeper struct {
	o Options

	mu      sync.Mutex
	writing map[string]*sync.Mutex // by tenant: one brief is written at a time
	plans   map[string]plan        // by tenant: the order a model gave today's lines
}

// New returns a keeper.
func New(o Options) *Keeper {
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Keeper{o: o, writing: map[string]*sync.Mutex{}, plans: map[string]plan{}}
}

// Bind gives the keeper what the chats' runner does, which is made after it:
// see Options.Ask and Options.Open. It is called before Start and before a
// request is served.
func (k *Keeper) Bind(ask func(context.Context, *tenant.Store, seam.Request) (seam.Response, error),
	open func(ctx context.Context, s *tenant.Store, title, words, outside string, sensitive bool) (string, error)) {
	k.o.Ask, k.o.Open = ask, open
}

func (k *Keeper) logf(format string, args ...any) {
	if k.o.Logf != nil {
		k.o.Logf(format, args...)
	}
}

// Start writes the briefs that are due, now and every brief.tick.
func (k *Keeper) Start(g Goer) {
	if k.o.Config.Tick <= 0 || k.o.Install == nil {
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

// Sweep writes the brief of every person whose time has come today and who
// has none yet. A person who paused their agents gets none until they go on.
func (k *Keeper) Sweep(ctx context.Context) {
	k.o.Install.Each(ctx, tenant.Walk{What: "brief", Held: unattended.Paused, Logf: k.logf}, func(ctx context.Context, _ tenant.Tenant, s *tenant.Store) error {
		p, err := ReadPerson(ctx, s)
		if err != nil || !p.On {
			return err
		}
		now := k.o.Now().In(p.Zone)
		due := p.at(now)
		if now.Before(due.Add(-p.PrepareBefore)) {
			return nil
		}
		if k.o.Off != nil {
			if off, err := k.o.Off(ctx, s, View); err != nil || off {
				return err
			}
		}
		has, err := written(ctx, s, now.Format(day))
		if err != nil {
			return err
		}
		if has {
			return k.dayGoesOn(ctx, s, p, now)
		}
		if now.Before(due) {
			return k.prepare(ctx, s, p, now)
		}
		n, err := k.Write(ctx, s, p)
		if err != nil {
			return err
		}
		if n > 0 && k.o.Notify != nil { // an empty brief is on the page, and no reason to ring
			k.o.Notify(s, notify.Event{Kind: notify.KindBrief, RequestID: audit.NewRequestID(), Asked: now.Sub(due) < onTime})
		}
		return nil
	})
}

const (
	day   = "2006-01-02"
	stamp = "2006-01-02T15:04:05.000Z"
)

// Person is one person's settings.
type Person struct {
	On                 bool
	Hour, Minute       int
	DueAhead, MaxItems int
	PrepareBefore      time.Duration
	// Dismissals of one sender's lines in DismissWindow turn the sender
	// down; TodayMax is the most notices sent for what is for today.
	Dismissals, TodayMax int
	DismissWindow        time.Duration
	Zone                 *time.Location
}

// at is the time of the brief on the day of now.
func (p Person) at(now time.Time) time.Time {
	return time.Date(now.Year(), now.Month(), now.Day(), p.Hour, p.Minute, 0, 0, p.Zone)
}

// ReadPerson reads one person's settings.
func ReadPerson(ctx context.Context, s *tenant.Store) (Person, error) {
	reg, err := settings.Registry()
	if err != nil {
		return Person{}, err
	}
	get := func(key string) string {
		v, gerr := tenantsettings.Get(ctx, s, reg, key)
		if gerr != nil && err == nil {
			err = gerr
		}
		return strings.TrimSpace(v)
	}
	p := Person{Hour: 7, Zone: time.Local}
	p.On, _ = strconv.ParseBool(get(KeyOn))
	if t, terr := time.Parse("15:04", get(KeyTime)); terr == nil {
		p.Hour, p.Minute = t.Hour(), t.Minute()
	}
	n, _ := strconv.Atoi(get(KeyDueAhead))
	p.DueAhead = min(max(n, 0), 30)
	n, _ = strconv.Atoi(get(KeyMaxItems))
	p.MaxItems = min(max(n, 1), 50)
	n, _ = strconv.Atoi(get(KeyDismissTimes))
	p.Dismissals = min(max(n, 0), 100)
	n, _ = strconv.Atoi(get(KeyTodayMax))
	p.TodayMax = min(max(n, 0), 50)
	p.PrepareBefore, _ = time.ParseDuration(get(KeyPrepareBefore))
	p.PrepareBefore = min(max(p.PrepareBefore, 0), 12*time.Hour)
	p.DismissWindow, _ = time.ParseDuration(get(KeyDismissWindow))
	if name := get(keyTimeZone); name != "" {
		if z, zerr := time.LoadLocation(name); zerr == nil {
			p.Zone = z
		}
	}
	return p, err
}

// The kinds of line, in the order a brief has them.
const (
	KindToday    = "today"
	KindOverdue  = "overdue"
	KindDue      = "due"
	KindAsk      = "ask"
	KindTomorrow = "tomorrow"
	KindNews     = "news" // what came in by mail, or changed in the calendar
	KindNote     = "note" // what Keystone turned down by itself
	KindProblem  = "problem"
)

// line is one line before it is kept.
type line struct {
	// sure says the person confirmed it and it is due: it has room before
	// anything else (P22-15).
	sure                         bool
	kind, ref, at, words, detail string
	left                         bool // there was no room, or a model left it out
}

func (l line) key() string { return l.kind + "/" + l.ref }

// Write gathers and keeps today's brief, and says how many lines it has. One
// that is there is written again: what the person already pressed on a line
// stays pressed.
func (k *Keeper) Write(ctx context.Context, s *tenant.Store, p Person) (int, error) {
	k.mu.Lock()
	one := k.writing[s.TenantID()]
	if one == nil {
		one = &sync.Mutex{}
		k.writing[s.TenantID()] = one
	}
	k.mu.Unlock()
	one.Lock()
	defer one.Unlock()

	now := k.o.Now().In(p.Zone)
	lines, err := k.gather(ctx, s, p, now)
	if err != nil {
		return 0, err
	}
	lines, byModel := k.order(s.TenantID(), now, lines, p.MaxItems)
	if err := keep(ctx, s, now, lines, byModel); err != nil {
		return 0, err
	}
	n := 0
	for _, l := range lines {
		if !l.left {
			n++
		}
	}
	return n, nil
}

func (k *Keeper) gather(ctx context.Context, s *tenant.Store, p Person, now time.Time) ([]line, error) {
	stopped, err := stoppedRefs(ctx, s)
	if err != nil {
		return nil, err
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, p.Zone)
	events, err := k.events(ctx, s, today)
	if err != nil {
		return nil, err
	}
	var first, last []line
	for _, e := range events {
		if stopped["event/"+series(e.ID)] || stopped["kind/"+KindTomorrow] && !e.Start.Before(today.AddDate(0, 0, 1)) || !e.End.After(now) && !e.AllDay {
			continue // told not to, or over already in a brief written late
		}
		l := eventLine(e, today)
		if e.Start.Before(today.AddDate(0, 0, 1)) {
			l.kind = KindToday
			first = append(first, l)
		} else {
			l.kind = KindTomorrow
			last = append(last, l)
		}
	}

	items, err := state.List(ctx, s, true, 1000)
	if err != nil {
		return nil, err
	}
	until := today.AddDate(0, 0, p.DueAhead).Format(day)
	var over, due, ask []line
	for _, it := range items {
		if stopped["state/"+it.ID] {
			continue
		}
		l := line{ref: it.ID, at: it.Due, words: Say(it)}
		switch {
		case it.Due != "" && it.Due < today.Format(day):
			l.kind, l.sure = KindOverdue, it.Confirmed
			over = append(over, l)
		case it.Due != "" && it.Due <= until:
			l.kind, l.sure = KindDue, it.Confirmed
			due = append(due, l)
		case !it.Confirmed && !stopped["kind/"+KindAsk]:
			l.kind = KindAsk
			ask = append(ask, l)
		}
	}
	// What is due comes before a question, and what is overdue before both.
	// Of what is overdue the newest matters most, and the list has it last.
	for i, j := 0, len(over)-1; i < j; i, j = i+1, j-1 {
		over[i], over[j] = over[j], over[i]
	}
	news, err := gatherNews(ctx, s, today, stopped)
	if err != nil {
		return nil, err
	}
	out := append(append(append(append(append(first, over...), due...), news...), ask...), last...)
	notes, err := gatherNotes(ctx, s, today)
	if err != nil {
		return nil, err
	}
	out = append(out, notes...)
	wrong, err := problems.List(ctx, s)
	if err != nil {
		return nil, err
	}
	for _, w := range wrong {
		out = append(out, line{kind: KindProblem, ref: w.Key, words: w.What})
	}
	return out, nil
}

// Say is a goal or promise as one line for the person.
func Say(it state.Item) string {
	switch {
	case it.Kind != state.KindPromise, it.Owes == state.OwesMe && it.Who == "":
		return sentence(it.Words)
	case it.Owes == state.OwesMe:
		return sentence(it.Words) + " (for " + it.Who + ")"
	case it.Who == "":
		return "Promised to you: " + it.Words
	}
	return sentence(it.Who) + " owes you: " + it.Words
}

func sentence(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

// series is the event a repeated one is an instance of: Google writes an
// instance's id as the event's own, an underscore and its time.
func series(id string) string {
	if base, at, ok := strings.Cut(id, "_"); ok && len(at) >= 8 && strings.Trim(at[:8], "0123456789") == "" {
		return base
	}
	return id
}

func eventLine(e google.Entry, today time.Time) line {
	l := line{ref: e.ID, words: e.Title, detail: e.Where}
	if e.AllDay {
		return l // no time of day: the page says all day
	}
	l.at = e.Start.Format("15:04")
	if e.Start.Before(today) {
		l.at = "00:00" // it began yesterday
	}
	return l
}

// events reads the person's calendar for today and tomorrow. One that does
// not answer is a problem on their list, and the brief is written without it.
// The read is a tool call Keystone makes by itself, so it is in their audit
// log as one.
func (k *Keeper) events(ctx context.Context, s *tenant.Store, today time.Time) ([]google.Entry, error) {
	if k.o.Agenda == nil {
		return nil, nil
	}
	to := today.AddDate(0, 0, 2)
	began := k.o.Now()
	list, connected, err := k.o.Agenda(ctx, s, today, to)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if !connected && err == nil {
		_, err := problems.End(ctx, s, ProblemCalendar, k.o.Now())
		return nil, err
	}
	sent, _ := json.Marshal(map[string]string{"from": today.Format(time.RFC3339), "to": to.Format(time.RFC3339)})
	entry := audit.Entry{Kind: audit.KindTool, RequestID: audit.NewRequestID(), Actor: "brief", Action: "calendar_list_events", Outcome: audit.OutcomeOK,
		Sent: string(sent), DurationMS: max(0, k.o.Now().Sub(began).Milliseconds())}
	if err != nil {
		entry.Outcome, entry.Received = audit.OutcomeError, err.Error()
	} else {
		got, _ := json.Marshal(list)
		entry.Received = string(got)
	}
	if _, aerr := audit.Append(ctx, s, entry); aerr != nil {
		return nil, fmt.Errorf("the calendar's read could not be recorded: %w", aerr)
	}
	if err != nil {
		return nil, problems.Raise(ctx, s, ProblemCalendar, "Your calendar could not be read for the brief: "+strings.TrimSuffix(err.Error(), ".")+".", "/settings/connectors", k.o.Now())
	}
	_, err = problems.End(ctx, s, ProblemCalendar, k.o.Now())
	return list, err
}

var errNoBrief = errors.New("there is no such line in your brief")
