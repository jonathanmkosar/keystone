package turn

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"keystone/internal/tools/browser"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"keystone/internal/api"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/internal/tools"
	"keystone/internal/tools/approval"
	"keystone/settings"
)

// This file is location when the agent needs it (P10-08). It changes
// P10-06: the position no longer waits for a tap on each message. An agent
// that needs to know where the person is calls get_location. Until the
// person allows it for their account, each call asks them first, with a
// card of three answers (approval.DefaultFor). Allowed, the tool asks the
// page the person has open for the position, on the turn's stream (the
// location_request event); the page asks the browser once, rounds the
// position, and answers with POST .../location; the server rounds again.
// With no page reading the turn, or no answer in time, the tool answers
// with the last position Keystone knew, if it is young enough, then the
// person's home place, then that no position is known. A run nobody
// follows, such as a scheduled run, a background task or a sub-agent,
// never waits. docs/architecture/location.md is the whole of it.

// ToolGetLocation is the tool's name.
const ToolGetLocation = "get_location"

// EventLocationRequest is the stream event of the tool asking the page for
// the position. It is sent pending, and again when the tool is done. It
// never holds a position.
const EventLocationRequest = "location_request"

// The settings of location when the agent needs it, in
// settings/location.json, beside P10-06's.
const (
	KeyLocationKeepFor         = "location.keep_for"
	KeyLocationComposerControl = "location.composer_control" // read by the page only
	KeyLocationSweepEvery      = "location.sweep_every"
	// KeyWeatherHome is the person's home place, the weather connector's
	// setting (P7-11). It is read when the registry has it: "latitude,
	// longitude" gives coordinates, and anything else is given to the model
	// as the place's name.
	KeyWeatherHome = "weather.home"
)

// The statuses of a location request.
const (
	LocationPending  = "pending"   // the page is asked
	LocationAnswered = "answered"  // the page gave a position
	LocationRefused  = "refused"   // the page gave none: the browser refused, or found none
	LocationTimedOut = "timed_out" // no answer within location.timeout
	LocationStopped  = "stopped"   // the turn was stopped while it waited
)

// Where a position came from.
const (
	SourceNow       = "now"        // the person's page, just now
	SourceLastKnown = "last known" // the last position Keystone read, younger than location.keep_for
	SourceHome      = "home"       // the person's home place
)

// The bounds of location.keep_for and location.sweep_every. They are not
// settings: they keep a value someone types within sense.
const (
	keepForMost      = 30 * 24 * time.Hour
	defaultKeepFor   = 6 * time.Hour
	sweepEveryLeast  = time.Minute
	sweepEveryMost   = 24 * time.Hour
	defaultSweep     = 10 * time.Minute
	problemMostChars = 300
	// waitMargin is kept back from the tool's own time limit, so a wait cut
	// short by it still leaves time to answer from the fallbacks.
	waitMargin = 500 * time.Millisecond
)

// LocationRequest is a location_request event's data, and what the answer
// route replies with.
type LocationRequest struct {
	// ID names the request in the answer route.
	ID     string `json:"id"`
	TurnID string `json:"turn_id"`
	ChatID string `json:"chat_id"`
	// CallID is the get_location call that asks, as its tool_call event gave it.
	CallID string `json:"call_id"`
	// Decimals is how many decimal places the page rounds to:
	// location.decimals.
	Decimals int `json:"decimals"`
	// TimeoutMS is how long the tool waits for the answer, in milliseconds:
	// location.timeout. Zero waits as long as the tool may run.
	TimeoutMS int64 `json:"timeout_ms"`
	// Status is pending, then answered, refused, timed_out or stopped.
	Status string    `json:"status"`
	Asked  time.Time `json:"asked"`
}

// LocationAnswer is the page's answer to one request: a position, already
// rounded by the page, or a problem in words when the browser gave none.
type LocationAnswer struct {
	// Request is the request's id.
	Request   string   `json:"request"`
	Latitude  *float64 `json:"latitude,omitempty"`
	Longitude *float64 `json:"longitude,omitempty"`
	// Problem says why there is no position, such as the browser's refusal.
	Problem string `json:"problem,omitempty"`
}

// Position is where get_location found the person.
type Position struct {
	// Known is false when no position and no home place is known.
	Known bool `json:"known"`
	// Latitude, Longitude and Decimals are the rounded position, when there
	// are coordinates.
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Decimals  int     `json:"decimals"`
	// Coordinates is false for a home place given only by its name.
	Coordinates bool `json:"coordinates"`
	// Source is now, last known or home.
	Source string `json:"source,omitempty"`
	// ReadAt is when a position from the page was read.
	ReadAt time.Time `json:"read_at"`
	// Place is the home place in the person's words, when it is not
	// coordinates.
	Place string `json:"place,omitempty"`
	// Why says, in a clause, why the page gave no position now.
	Why string `json:"why,omitempty"`
}

// The location_request event joins the stream's documented events.
func init() {
	streamEvents = append(streamEvents, api.EventDoc{
		Name:        EventLocationRequest,
		Description: "get_location asks the page for the person's position (status pending), or is done asking (answered, refused, timed_out or stopped). It replaces an earlier location_request event with the same id. The page asks the browser once, rounds the position to decimals, and answers with POST .../location. It never holds a position (P10-08).",
		Data:        LocationRequest{},
	})
}

// AddLocationTool registers get_location. It is called where the server's
// tools are put together (app.Tools).
func AddLocationTool(reg *tools.Registry) error {
	return reg.Add(getLocationTool())
}

func getLocationTool() tools.Tool {
	return tools.Tool{
		Name:        ToolGetLocation,
		Description: "The person's approximate position: latitude and longitude, rounded to their setting (about 1 km unless they changed it), and where it came from: their device now, the last position Keystone knew, or their home place. Use it when an answer depends on where the person is, such as the weather, sunrise and sunset, or what is nearby, and they have not said. It takes no input. The person allows it once for their account; until then each call asks them first.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
		// It reads, and its result is what Keystone keeps for the person: not
		// outside content (P7-02). It asks first all the same, until the
		// person allows it (approval.DefaultFor).
		ReadOnly: true,
		Inside:   true,
		Describe: func(json.RawMessage) string {
			return "Read your approximate location, rounded, from the page you have open, or the last one Keystone knew, or your home place."
		},
		Run: func(ctx context.Context, in tools.Input) (string, error) {
			p, err := locate(ctx, in)
			if err != nil {
				return "", err
			}
			return p.Words(), nil
		},
	}
}

// PersonPosition is the person's position as get_location finds it, for a
// tool of another lane that needs it (the weather connector, P7-11). It
// keeps to get_location's policy: with always, the page is asked as the
// tool would ask it, then the fallbacks; with anything else (ask, never,
// or the default), only the home place is given, since nobody was asked.
// It is called from inside a tool call, which is recorded as every call is.
func PersonPosition(ctx context.Context, in tools.Input) (Position, error) {
	if in.Store == nil {
		return Position{}, errors.New("get_location: there is no store to read")
	}
	var p string
	err := in.Store.DB().QueryRowContext(ctx, "SELECT policy FROM tool_policies WHERE tool = ?", ToolGetLocation).Scan(&p)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Position{}, err
	}
	if approval.Policy(p) == approval.Always {
		return locate(ctx, in)
	}
	reg, err := settings.Registry()
	if err != nil {
		return Position{}, err
	}
	d := decimalsOf(ctx, in.Store, reg)
	return homePosition(ctx, in.Store, reg, d, "the person has not allowed Keystone to read their location for their account"), nil
}

// locatingKey carries the turn a tool runs in through its context.
type locatingKey struct{}

// locating is what get_location needs of the turn it runs in.
type locating struct {
	r *Runner
	t row
}

// withLocating gives a tool call's context the turn it runs in, so that
// get_location can ask the page that follows the turn.
func (r *Runner) withLocating(ctx context.Context, t row) context.Context {
	return context.WithValue(ctx, locatingKey{}, locating{r: r, t: t})
}

// locate finds the person: the page, when one follows the turn, then the
// last known position, then the home place. Each position with
// coordinates is kept beside the call it answered.
func locate(ctx context.Context, in tools.Input) (Position, error) {
	if in.Store == nil {
		return Position{}, errors.New("get_location: there is no store to read")
	}
	l, inTurn := ctx.Value(locatingKey{}).(locating)
	var reg []settings.Setting
	if inTurn {
		if err := l.r.setup(); err != nil {
			return Position{}, err
		}
		reg = l.r.reg
	} else {
		var err error
		if reg, err = settings.Registry(); err != nil {
			return Position{}, err
		}
	}
	s := in.Store
	d := decimalsOf(ctx, s, reg)
	keep := keepForOf(ctx, s, reg)
	why := "this run has no page that could be asked"
	if inTurn {
		got, w := l.ask(ctx, s, in.CallID, d, timeoutOf(ctx, s, reg))
		if got.Known {
			if keep > 0 {
				if err := keepLast(s, got); err != nil {
					return Position{}, err
				}
			}
			l.kept(s, in.CallID, got)
			return got, nil
		}
		why = w
	}
	p, ok, err := lastKnown(ctx, s, keep, time.Now())
	if err != nil {
		return Position{}, err
	}
	if ok {
		p.Why = why
	} else {
		p = homePosition(ctx, s, reg, d, why)
	}
	if inTurn {
		l.kept(s, in.CallID, p)
	}
	return p, nil
}

// kept keeps an answer beside the turn's call, and logs a row that could
// not be written: the answer stands.
func (l locating) kept(s *tenant.Store, callID string, p Position) {
	if err := keepAnswer(s, l.t.ID, callID, p); err != nil {
		l.r.logf("turns: %s turn %s: keeping the position get_location gave: %v", l.t.requestID, l.t.ID, err)
	}
}

// ask sends the page that follows the turn a location_request and waits
// for its answer, for wait at most (zero: as long as the call may run). It
// returns no position, and why, when no page follows the turn, the page
// gives none, or the wait ends.
func (l locating) ask(ctx context.Context, s *tenant.Store, callID string, decimals int, wait time.Duration) (Position, string) {
	r, t := l.r, l.t
	key := s.TenantID() + "/" + t.ID
	if r.readers(key) == 0 {
		return Position{}, "no page of theirs has this chat open"
	}
	id, err := newID()
	if err != nil {
		r.logf("turns: %s turn %s: naming a location request: %v", t.requestID, t.ID, err)
		return Position{}, "Keystone could not ask their page"
	}
	if dl, ok := ctx.Deadline(); ok && (wait <= 0 || time.Until(dl)-waitMargin < wait) {
		wait = max(time.Until(dl)-waitMargin, time.Millisecond)
	}
	req := LocationRequest{ID: id, TurnID: t.ID, ChatID: t.ChatID, CallID: callID, Decimals: decimals, TimeoutMS: wait.Milliseconds(), Status: LocationPending, Asked: time.Now().UTC()}
	answers := r.awaitLocation(key, id)
	defer r.forgetLocation(key, id)
	say := func(req LocationRequest) {
		if err := emitOne(s, t.ID, EventLocationRequest, req); err != nil && !errors.Is(err, errNoTurn) {
			r.logf("turns: %s turn %s: writing a location request: %v", t.requestID, t.ID, err)
		}
		r.wake(key)
	}
	say(req)

	var timer <-chan time.Time
	if wait > 0 {
		tm := time.NewTimer(wait)
		defer tm.Stop()
		timer = tm.C
	}
	var ans LocationAnswer
	var got bool
	select {
	case ans = <-answers:
		got = true
	case <-timer:
	case <-ctx.Done():
	}
	if !got {
		// An answer that came as the wait ended is still taken.
		r.forgetLocation(key, id)
		select {
		case ans = <-answers:
			got = true
		default:
		}
	}
	switch {
	case got && ans.Latitude != nil && ans.Longitude != nil:
		req.Status = LocationAnswered
		say(req)
		// The route rounded it; a setting lowered meanwhile is kept too.
		return Position{Known: true, Coordinates: true, Latitude: roundTo(*ans.Latitude, decimals), Longitude: roundTo(*ans.Longitude, decimals), Decimals: decimals, Source: SourceNow, ReadAt: time.Now().UTC()}, ""
	case got:
		req.Status = LocationRefused
		say(req)
		return Position{}, "their device gave none (" + strings.TrimSuffix(ans.Problem, ".") + ")"
	case ctx.Err() != nil:
		req.Status = LocationStopped
		say(req)
		return Position{}, "the call was stopped before their device answered"
	}
	req.Status = LocationTimedOut
	say(req)
	return Position{}, "their device did not answer within " + wait.Round(time.Second).String()
}

// locators is what the runner holds in memory for get_location: how many
// streams of each turn are being read, and the requests that wait for a
// page's answer. A restart loses nothing a turn needs: a request that was
// waiting ends with its turn.
type locators struct {
	mu      sync.Mutex
	streams map[string]int                 // tenant/turn: streams being read
	waits   map[string]chan LocationAnswer // tenant/turn/request: the answer, once
}

// reading counts one stream of a turn being read, until the function it
// returns is called.
func (r *Runner) reading(key string) func() {
	l := &r.places
	l.mu.Lock()
	if l.streams == nil {
		l.streams = map[string]int{}
	}
	l.streams[key]++
	l.mu.Unlock()
	return func() {
		l.mu.Lock()
		if l.streams[key]--; l.streams[key] <= 0 {
			delete(l.streams, key)
		}
		l.mu.Unlock()
	}
}

// readers is how many streams of a turn are being read now.
func (r *Runner) readers(key string) int {
	r.places.mu.Lock()
	defer r.places.mu.Unlock()
	return r.places.streams[key]
}

func (r *Runner) awaitLocation(key, id string) <-chan LocationAnswer {
	l := &r.places
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.waits == nil {
		l.waits = map[string]chan LocationAnswer{}
	}
	ch := make(chan LocationAnswer, 1)
	l.waits[key+"/"+id] = ch
	return ch
}

func (r *Runner) forgetLocation(key, id string) {
	r.places.mu.Lock()
	delete(r.places.waits, key+"/"+id)
	r.places.mu.Unlock()
}

// deliverLocation hands a page's answer to the request that waits for it.
// It reports false when no request of that id waits: it was answered, its
// wait ended, or there never was one.
func (r *Runner) deliverLocation(key, id string, a LocationAnswer) bool {
	l := &r.places
	l.mu.Lock()
	defer l.mu.Unlock()
	ch, ok := l.waits[key+"/"+id]
	if !ok {
		return false
	}
	delete(l.waits, key+"/"+id)
	ch <- a // the channel holds one, and only this call sends on it
	return true
}

// whyAsk is the sentence a card gives for asking: askWhy's, except for
// get_location under its default, which says why a tool that only reads
// asks.
func whyAsk(tool string, reason approval.Reason, outside string, set, policiesRead bool) string {
	if tool == browser.PayName && reason == approval.ReasonOthers {
		return WhyPay // decision 1022
	}
	if tool == ToolGetLocation && reason == approval.ReasonPolicy && policiesRead && !set {
		return "Asking because an agent reads your location only once you allow it."
	}
	if tool == browser.AllowSiteName { // P10-26
		return "Asking because this opens a site the agent's browser was set not to open. Only your answer opens it."
	}
	if tool == approval.LeaveTool { // P10-23 (leave.go)
		return "Asking because this is your one answer for the whole task. Nothing can answer it for you."
	}
	return askWhy(reason, outside, set, policiesRead)
}

// Words is the tool's result: what the model reads.
func (p Position) Words() string {
	at := func() string {
		return fmt.Sprintf("%s, %s (rounded to about %s)", formatCoordinate(p.Latitude, p.Decimals), formatCoordinate(p.Longitude, p.Decimals), distanceWords(p.Decimals))
	}
	switch {
	case p.Source == SourceNow:
		return "The person's approximate location: " + at() + ", read from their device just now."
	case p.Source == SourceLastKnown:
		return "The person's approximate location: " + at() + ", the last position Keystone knew, read " + ageWords(time.Since(p.ReadAt)) + ". Their position now is not known: " + p.Why + "."
	case p.Source == SourceHome && p.Coordinates:
		return "The person's home place, as they set it: " + at() + ". Their position now is not known: " + p.Why + "."
	case p.Source == SourceHome:
		return "The person's home place, as they set it: " + p.Place + ". Their position now is not known: " + p.Why + "."
	}
	return "No position is known: " + p.Why + ", Keystone knows no recent position, and no home place is set. If the answer depends on where the person is, ask them."
}

// ageWords says how long ago, in round words.
func ageWords(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "less than a minute ago"
	case d < 2*time.Minute:
		return "a minute ago"
	case d < time.Hour:
		return strconv.Itoa(int(d/time.Minute)) + " minutes ago"
	case d < 2*time.Hour:
		return "about an hour ago"
	case d < 48*time.Hour:
		return "about " + strconv.Itoa(int(d/time.Hour)) + " hours ago"
	}
	return "about " + strconv.Itoa(int(d/(24*time.Hour))) + " days ago"
}

// settingOf reads the value in force for a tenant: its own, or the default.
func settingOf(ctx context.Context, s *tenant.Store, reg []settings.Setting, key string) string {
	if _, ok := settings.Lookup(reg, key); !ok {
		return ""
	}
	v, err := tenantsettings.Get(ctx, s, reg, key)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(v)
}

func decimalsOf(ctx context.Context, s *tenant.Store, reg []settings.Setting) int {
	n, err := strconv.Atoi(settingOf(ctx, s, reg, KeyLocationDecimals))
	if err != nil {
		return defaultLocationDecimals
	}
	return clampDecimals(n)
}

// keepForOf reads location.keep_for, within its bounds. Zero keeps no last
// position.
func keepForOf(ctx context.Context, s *tenant.Store, reg []settings.Setting) time.Duration {
	d, err := time.ParseDuration(settingOf(ctx, s, reg, KeyLocationKeepFor))
	if err != nil || d < 0 {
		return defaultKeepFor
	}
	return min(d, keepForMost)
}

// timeoutOf reads location.timeout: how long the tool waits for the page.
// Zero waits as long as the call may run.
func timeoutOf(ctx context.Context, s *tenant.Store, reg []settings.Setting) time.Duration {
	d, err := time.ParseDuration(settingOf(ctx, s, reg, KeyLocationTimeout))
	if err != nil || d < 0 {
		return 10 * time.Second
	}
	return d
}

// keepLast keeps a reading as the person's last known position, in place
// of the one before.
func keepLast(s *tenant.Store, p Position) error {
	_, err := s.DB().Exec(`INSERT INTO location_last(one, latitude, longitude, decimals, read_at) VALUES(1, ?, ?, ?, ?)
		ON CONFLICT(one) DO UPDATE SET latitude = excluded.latitude, longitude = excluded.longitude, decimals = excluded.decimals, read_at = excluded.read_at`,
		p.Latitude, p.Longitude, p.Decimals, p.ReadAt.UTC().Format(timeLayout))
	return err
}

// keepTapped keeps the position a person sent with a message, by the
// composer's control (P10-06), as their last known position: it is a
// reading like any other.
func (r *Runner) keepTapped(ctx context.Context, s *tenant.Store, sent *SentLocation) {
	if sent == nil || keepForOf(ctx, s, r.reg) <= 0 {
		return
	}
	p := Position{Latitude: sent.Latitude, Longitude: sent.Longitude, Decimals: sent.Decimals, ReadAt: time.Now().UTC()}
	if err := keepLast(s, p); err != nil {
		r.logf("turns: tenant %s: keeping the position sent with a message as the last known one: %v", s.TenantID(), err)
	}
}

// lastKnown is the person's last known position when it is younger than
// keep. An older one is removed.
func lastKnown(ctx context.Context, s *tenant.Store, keep time.Duration, now time.Time) (Position, bool, error) {
	if _, err := s.DB().ExecContext(ctx, "DELETE FROM location_last WHERE read_at < ?", now.Add(-keep).UTC().Format(timeLayout)); err != nil {
		return Position{}, false, err
	}
	var p Position
	var at string
	err := s.DB().QueryRowContext(ctx, "SELECT latitude, longitude, decimals, read_at FROM location_last WHERE one = 1").Scan(&p.Latitude, &p.Longitude, &p.Decimals, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return Position{}, false, nil
	}
	if err != nil {
		return Position{}, false, err
	}
	if p.ReadAt, err = time.Parse(timeLayout, at); err != nil {
		return Position{}, false, err
	}
	p.Known, p.Coordinates, p.Source = true, true, SourceLastKnown
	return p, true, nil
}

// homeCoordinates reads "latitude, longitude".
var homeCoordinates = regexp.MustCompile(`^\s*([-+]?\d{1,3}(?:\.\d+)?)\s*,\s*([-+]?\d{1,3}(?:\.\d+)?)\s*$`)

// homePosition is the person's home place, from weather.home, or no
// position at all.
func homePosition(ctx context.Context, s *tenant.Store, reg []settings.Setting, decimals int, why string) Position {
	home := settingOf(ctx, s, reg, KeyWeatherHome)
	if home == "" {
		return Position{Why: why}
	}
	if m := homeCoordinates.FindStringSubmatch(home); m != nil {
		lat, _ := strconv.ParseFloat(m[1], 64)
		lon, _ := strconv.ParseFloat(m[2], 64)
		if math.Abs(lat) <= 90 && math.Abs(lon) <= 180 {
			return Position{Known: true, Coordinates: true, Latitude: roundTo(lat, decimals), Longitude: roundTo(lon, decimals), Decimals: decimals, Source: SourceHome, Why: why}
		}
	}
	if utf8.RuneCountInString(home) > problemMostChars {
		home = string([]rune(home)[:problemMostChars])
	}
	return Position{Known: true, Source: SourceHome, Place: home, Why: why}
}

// keepAnswer keeps a position with coordinates beside the turn and the
// call it answered. It reports whether the row was written; the answer
// stands either way.
func keepAnswer(s *tenant.Store, turnID, callID string, p Position) error {
	if !p.Known || !p.Coordinates || turnID == "" {
		return nil
	}
	read := ""
	if !p.ReadAt.IsZero() {
		read = p.ReadAt.UTC().Format(timeLayout)
	}
	_, err := s.DB().Exec(`INSERT INTO location_answers(turn_id, call_id, source, latitude, longitude, decimals, read_at, at) VALUES(?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(turn_id, call_id) DO UPDATE SET source = excluded.source, latitude = excluded.latitude, longitude = excluded.longitude,
			decimals = excluded.decimals, read_at = excluded.read_at, at = excluded.at`,
		turnID, callID, p.Source, p.Latitude, p.Longitude, p.Decimals, read, stamp())
	return err
}

// withoutPositions takes every position a turn's calls read out of a text,
// so the memory pass, which reads the reply, never sees one even when the
// model wrote it into its words.
func withoutPositions(s *tenant.Store, turnID, text string) string {
	rows, err := s.DB().Query("SELECT latitude, longitude, decimals FROM location_answers WHERE turn_id = ?", turnID)
	if err != nil {
		return text
	}
	defer rows.Close()
	for rows.Next() {
		var lat, lon float64
		var d int
		if rows.Scan(&lat, &lon, &d) == nil {
			text = withoutPositionsIn(text, []float64{lat, lon}, d)
		}
	}
	return text
}

// withoutPositionsIn takes coordinates out of a text: each as it was
// written with its decimals, as Go writes it, and without its sign, the
// longest first.
func withoutPositionsIn(text string, values []float64, decimals int) string {
	seen := map[string]bool{}
	var cut []string
	for _, v := range values {
		for _, w := range []float64{v, math.Abs(v)} {
			for _, c := range []string{formatCoordinate(w, decimals), strconv.FormatFloat(w, 'f', -1, 64)} {
				if !seen[c] && strings.Trim(c, "-0.") != "" {
					seen[c] = true
					cut = append(cut, c)
				}
			}
		}
	}
	sort.Slice(cut, func(i, j int) bool { return len(cut[i]) > len(cut[j]) })
	for _, c := range cut {
		text = strings.ReplaceAll(text, c, "[a position]")
	}
	return text
}

// SweepLocations removes, now and every location.sweep_every, each
// person's last known position once it is older than their
// location.keep_for. The server calls it once, when it starts.
func (r *Runner) SweepLocations() {
	if r.o.Install == nil || r.setup() != nil {
		return
	}
	every := defaultSweep
	if s, ok := settings.Lookup(r.reg, KeyLocationSweepEvery); ok {
		if d, err := time.ParseDuration(s.Default); err == nil && d >= sweepEveryLeast && d <= sweepEveryMost {
			every = d
		} else {
			r.logf("turns: the setting %s does not read as a time from %s to %s, so the sweep runs every %s", KeyLocationSweepEvery, sweepEveryLeast, sweepEveryMost, every)
		}
	}
	r.mu.Lock()
	if r.closing {
		r.mu.Unlock()
		return
	}
	r.wg.Add(1)
	r.mu.Unlock()
	go func() {
		defer r.wg.Done()
		tick := time.NewTicker(every)
		defer tick.Stop()
		for {
			r.SweepLocationsNow(time.Now())
			select {
			case <-r.base.Done():
				return
			case <-tick.C:
			}
		}
	}()
}

// SweepLocationsNow removes, for every tenant, a last known position older
// than the tenant's location.keep_for, and returns how many it removed. A
// check calls it with a clock of its own.
func (r *Runner) SweepLocationsNow(now time.Time) int {
	if r.o.Install == nil || r.setup() != nil {
		return 0
	}
	n := 0
	for _, t := range r.o.Install.Tenants() {
		if r.isClosing() {
			return n
		}
		s, err := r.o.Install.Store(t.ID)
		if err != nil {
			r.logf("turns: the location sweep: opening tenant %s: %v", t.ID, err)
			continue
		}
		keep := keepForOf(r.base, s, r.reg)
		res, err := s.DB().Exec("DELETE FROM location_last WHERE read_at < ?", now.Add(-keep).UTC().Format(timeLayout))
		if err != nil {
			r.logf("turns: the location sweep of tenant %s: %v", t.ID, err)
		} else if k, _ := res.RowsAffected(); k > 0 {
			n += int(k)
		}
		s.Close()
	}
	return n
}
