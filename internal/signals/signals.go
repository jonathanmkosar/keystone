// Package signals is each person's signal inbox (P22-10, section 1b of
// docs/plan/SPEC-version-five.md): what is new in their mail and their
// calendar, asked for every couple of minutes and written down once.
//
// It reads and changes nothing at Google. A message's own words are not
// kept, only its head and Gmail's short snippet. The rows are in the
// person's second file, watch.db. docs/architecture/signals.md describes it.
package signals

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"keystone/internal/audit"
	"keystone/internal/google"
	"keystone/internal/problems"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/internal/unattended"
	"keystone/settings"
)

// The settings, in settings/brief.json.
const (
	KeyOn            = "signals.on"
	KeyPoll          = "signals.poll"
	KeyAskTimeout    = "signals.ask_timeout"
	KeyFirstDays     = "signals.first_days"
	KeyFirstMost     = "signals.first_most"
	KeyCatchUpDays   = "signals.catch_up_days"
	KeyCalendars     = "signals.calendars"
	KeyCalendarAhead = "signals.calendar_ahead"
	KeyKeepFor       = "signals.keep_for"

	keyTimeZone = "agents.time_zone"
)

// The two sources.
const (
	Gmail    = "gmail"
	Calendar = "calendar"
)

// The kinds of signal.
const (
	MailIn         = "mail_in"
	MailOut        = "mail_out"
	EventNew       = "event_new"
	EventChanged   = "event_changed"
	EventCancelled = "event_cancelled"
)

// How a signal stands.
const (
	New     = "new"
	Filed   = "filed"
	Brief   = "brief"
	Today   = "today"
	Waiting = "waiting"
	Stuck   = "stuck"
)

const (
	stamp = "2006-01-02T15:04:05.000Z"
	// quietFor is how long quiet asks are counted into one line of the
	// audit log.
	quietFor = time.Hour
	// longestWait is the most a source that fails is left alone for.
	longestWait = time.Hour
	// mostEvents is the most events of one calendar that are compared.
	mostEvents = 2000
)

// Problem is the key of a source that does not answer, on the person's list.
func Problem(source string) string { return "signals." + source }

// Config is the install's settings.
type Config struct{ Poll, AskTimeout time.Duration }

// ReadConfig reads the install's settings.
func ReadConfig(get func(key string) (string, bool)) (c Config, err error) {
	for _, r := range []struct {
		key  string
		into *time.Duration
	}{{KeyPoll, &c.Poll}, {KeyAskTimeout, &c.AskTimeout}} {
		v, _ := get(r.key)
		if *r.into, err = time.ParseDuration(v); err != nil || *r.into < 0 {
			return Config{}, fmt.Errorf("%s: %q is not a length of time", r.key, v)
		}
	}
	return c, nil
}

// Goer runs a function in a goroutine that ends when the server stops.
type Goer interface {
	Go(f func(ctx context.Context)) bool
}

// Reader is a person's own Gmail or Calendar, opened to read, as
// connectors.Options.GoogleReader gives it.
type Reader func(ctx context.Context, s *tenant.Store, want google.Service) (a google.API, clean func(error) error, connected bool, err error)

// Options are what a Keeper is made with.
type Options struct {
	Install *tenant.Install
	Config  Config
	Logf    func(format string, args ...any)
	Now     func() time.Time
	Google  Reader
	// Off says whether the person does not have the brief, which is all the
	// inbox is for.
	Off func(ctx context.Context, s *tenant.Store) (bool, error)
}

// Keeper asks the sources and keeps the inbox.
type Keeper struct{ o Options }

// NewKeeper returns a keeper.
func NewKeeper(o Options) *Keeper {
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Keeper{o: o}
}

func (k *Keeper) logf(format string, args ...any) {
	if k.o.Logf != nil {
		k.o.Logf(format, args...)
	}
}

// Start asks every person's sources, now and every signals.poll.
func (k *Keeper) Start(g Goer) {
	if k.o.Config.Poll <= 0 || k.o.Install == nil || k.o.Google == nil {
		return
	}
	g.Go(func(ctx context.Context) {
		for {
			k.Sweep(ctx)
			select {
			case <-ctx.Done():
				return
			case <-time.After(k.o.Config.Poll):
			}
		}
	})
}

// Sweep asks what is new for each person in turn. A person who paused their
// agents is not asked for until they go on.
func (k *Keeper) Sweep(ctx context.Context) {
	k.o.Install.Each(ctx, tenant.Walk{What: "signals", Held: unattended.Paused, Logf: k.logf}, func(ctx context.Context, _ tenant.Tenant, s *tenant.Store) error {
		return k.Ask(ctx, s)
	})
}

// Person is one person's settings.
type Person struct {
	On                                bool
	FirstDays, FirstMost, CatchUpDays int
	CalendarAhead                     int
	KeepFor                           time.Duration
	Calendars                         []string
	Zone                              *time.Location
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
	number := func(key string, least, most int) int {
		n, _ := strconv.Atoi(get(key))
		return min(max(n, least), most)
	}
	p := Person{Zone: time.Local, FirstDays: number(KeyFirstDays, 1, 90), FirstMost: number(KeyFirstMost, 0, 5000),
		CatchUpDays: number(KeyCatchUpDays, 1, 90), CalendarAhead: number(KeyCalendarAhead, 1, 366)}
	p.On, _ = strconv.ParseBool(get(KeyOn))
	p.KeepFor, _ = time.ParseDuration(get(KeyKeepFor))
	p.Calendars = []string{""} // the main one
	for _, c := range strings.FieldsFunc(get(KeyCalendars), func(r rune) bool { return r == ',' || r == '\n' || r == ' ' }) {
		p.Calendars = append(p.Calendars, c)
	}
	if name := get(keyTimeZone); name != "" {
		if z, zerr := time.LoadLocation(name); zerr == nil {
			p.Zone = z
		}
	}
	return p, err
}

// source is one row of signal_sources.
type source struct {
	name, marker         string
	asked, next, quietAt time.Time
	fails, quiet         int
}

func (k *Keeper) source(ctx context.Context, db *sql.DB, name string) (source, error) {
	r := source{name: name}
	var asked, next, quiet string
	err := db.QueryRowContext(ctx, "SELECT marker, asked_at, next_at, fails, quiet, quiet_since FROM signal_sources WHERE source = ?", name).
		Scan(&r.marker, &asked, &next, &r.fails, &r.quiet, &quiet)
	if err == sql.ErrNoRows {
		return r, nil
	}
	r.asked, _ = time.Parse(stamp, asked)
	r.next, _ = time.Parse(stamp, next)
	r.quietAt, _ = time.Parse(stamp, quiet)
	return r, err
}

func at(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(stamp)
}

func (r source) keep(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `INSERT INTO signal_sources(source, marker, asked_at, next_at, fails, quiet, quiet_since) VALUES(?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(source) DO UPDATE SET marker = excluded.marker, asked_at = excluded.asked_at, next_at = excluded.next_at,
			fails = excluded.fails, quiet = excluded.quiet, quiet_since = excluded.quiet_since`,
		r.name, r.marker, at(r.asked), at(r.next), r.fails, r.quiet, at(r.quietAt))
	return err
}

// Ask asks one person's sources what is new. A source that fails is a
// problem on their list and never stops the other.
func (k *Keeper) Ask(ctx context.Context, s *tenant.Store) error {
	p, err := ReadPerson(ctx, s)
	if err != nil || !p.On {
		return err
	}
	if k.o.Off != nil {
		if off, err := k.o.Off(ctx, s); err != nil || off {
			return err
		}
	}
	for _, a := range []struct {
		name string
		want google.Service
		ask  func(context.Context, *tenant.Store, *sql.DB, Person, google.API, *source) (int, error)
	}{{Calendar, google.Calendar, k.askCalendar}, {Gmail, google.Gmail, k.askMail}} {
		if err := k.askOne(ctx, s, p, a.name, a.want, a.ask); err != nil {
			return err
		}
	}
	return nil
}

func (k *Keeper) askOne(ctx context.Context, s *tenant.Store, p Person, name string, want google.Service,
	ask func(context.Context, *tenant.Store, *sql.DB, Person, google.API, *source) (int, error)) error {
	api, clean, connected, err := k.o.Google(ctx, s, want)
	if !connected && err == nil {
		_, err := problems.End(ctx, s, Problem(name), k.o.Now())
		return err
	}
	db, derr := s.Watch()
	if derr != nil {
		return derr
	}
	r, derr := k.source(ctx, db, name)
	if derr != nil {
		return derr
	}
	now := k.o.Now()
	if now.Before(r.next) {
		return nil
	}
	n := 0
	if err == nil {
		asking := ctx
		if k.o.Config.AskTimeout > 0 {
			var cancel context.CancelFunc
			asking, cancel = context.WithTimeout(ctx, k.o.Config.AskTimeout)
			defer cancel()
		}
		n, err = ask(asking, s, db, p, api, &r)
		if err != nil {
			err = clean(err)
		}
	}
	if ctx.Err() != nil {
		return ctx.Err() // the server is stopping: what was kept is kept, and it is asked again
	}
	took := max(0, k.o.Now().Sub(now).Milliseconds())
	if err != nil {
		r.fails++
		r.next = now.Add(min(k.o.Config.Poll<<min(r.fails, 10), longestWait))
		if err := r.keep(ctx, db); err != nil {
			return err
		}
		if err := k.record(ctx, s, name, audit.OutcomeError, err.Error(), took); err != nil {
			return err
		}
		what := "Your mail could not be read: "
		if name == Calendar {
			what = "Your calendar could not be read: "
		}
		return problems.Raise(ctx, s, Problem(name), what+strings.TrimSuffix(err.Error(), ".")+".", "/settings/connectors", now)
	}
	r.asked, r.next, r.fails = now, time.Time{}, 0
	quiet := r.quiet
	switch {
	case n > 0:
		r.quiet, r.quietAt = 0, time.Time{}
	case r.quietAt.IsZero():
		r.quiet, r.quietAt = 1, now
	default:
		r.quiet++
	}
	hour := r.quiet > 0 && now.Sub(r.quietAt) >= quietFor
	if hour {
		quiet = r.quiet
		r.quiet, r.quietAt = 0, time.Time{}
	}
	if err := r.keep(ctx, db); err != nil {
		return err
	}
	if n > 0 || hour {
		got, _ := json.Marshal(map[string]int{"new": n, "quiet_asks": quiet})
		if err := k.record(ctx, s, name, audit.OutcomeOK, string(got), took); err != nil {
			return err
		}
	}
	if hour && p.KeepFor > 0 {
		if _, err := db.ExecContext(ctx, "DELETE FROM signals WHERE at < ? AND state != ?", at(now.Add(-p.KeepFor)), Waiting); err != nil {
			return err
		}
	}
	_, err = problems.End(ctx, s, Problem(name), now)
	return err
}

// record writes one ask into the person's audit log.
func (k *Keeper) record(ctx context.Context, s *tenant.Store, name string, how audit.Outcome, got string, took int64) error {
	_, err := audit.Append(ctx, s, audit.Entry{Kind: audit.KindTool, RequestID: audit.NewRequestID(), Actor: "signals", Action: name + "_whats_new",
		Outcome: how, Sent: `{"since":"the last time"}`, Received: got, DurationMS: took})
	if err != nil {
		return fmt.Errorf("asking %s what is new could not be recorded: %w", name, err)
	}
	return nil
}

// Signal is one thing that came in.
type Signal struct {
	ID      int64     `json:"id"`
	Source  string    `json:"source"`
	Ref     string    `json:"ref"`
	Kind    string    `json:"kind"`
	Thread  string    `json:"thread,omitempty"`
	Who     string    `json:"who,omitempty"`
	Towards string    `json:"towards,omitempty"`
	Subject string    `json:"subject"`
	Snippet string    `json:"snippet,omitempty"`
	Labels  []string  `json:"-"`
	Bulk    bool      `json:"-"`
	At      time.Time `json:"at"`
	Starts  time.Time `json:"starts,omitzero"`
	State   string    `json:"state"`
	Line    string    `json:"line,omitempty"`
	Why     string    `json:"why,omitempty"`
	Tries   int       `json:"-"`
}

type execer interface {
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
}

// put writes a signal down once, and says whether it was new.
func put(ctx context.Context, db execer, g Signal, now time.Time) (int, error) {
	bulk := 0
	if g.Bulk {
		bulk = 1
	}
	res, err := db.ExecContext(ctx, `INSERT INTO signals(source, ref, kind, thread, who, towards, subject, snippet, labels, bulk, at, starts, seen_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(source, ref) DO NOTHING`,
		g.Source, g.Ref, g.Kind, g.Thread, g.Who, g.Towards, g.Subject, g.Snippet, strings.Join(g.Labels, " "), bulk, at(g.At), at(g.Starts), at(now))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// List returns the signals in one of the states, the newest first.
func List(ctx context.Context, s *tenant.Store, most int, states ...string) ([]Signal, error) {
	out := []Signal{}
	if has, err := s.HasWatch(); err != nil || !has {
		return out, err
	}
	db, err := s.Watch()
	if err != nil {
		return nil, err
	}
	args := []any{}
	for _, st := range states {
		args = append(args, st)
	}
	return read(ctx, db, "state IN ("+strings.TrimSuffix(strings.Repeat("?,", len(states)), ",")+") ORDER BY at DESC, id DESC LIMIT ?", append(args, most)...)
}

func read(ctx context.Context, db *sql.DB, where string, args ...any) ([]Signal, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, source, ref, kind, thread, who, towards, subject, snippet, labels, bulk, at, starts, state, line, why, tries
		FROM signals WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Signal{}
	for rows.Next() {
		var g Signal
		var labels, when, starts string
		if err := rows.Scan(&g.ID, &g.Source, &g.Ref, &g.Kind, &g.Thread, &g.Who, &g.Towards, &g.Subject, &g.Snippet, &labels, &g.Bulk, &when, &starts, &g.State, &g.Line, &g.Why, &g.Tries); err != nil {
			return nil, err
		}
		g.Labels = strings.Fields(labels)
		g.At, _ = time.Parse(stamp, when)
		g.Starts, _ = time.Parse(stamp, starts)
		out = append(out, g)
	}
	return out, rows.Err()
}
