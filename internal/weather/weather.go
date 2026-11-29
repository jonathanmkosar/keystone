// Package weather is the weather connector's sources and words (P7-11). It
// asks the weather services for a place's forecast, current conditions,
// past days, air quality and alerts, turns a place's name into coordinates,
// and writes each answer as numbers and short labels in the person's units
// with one line naming the source that answered.
//
// The sources are tried in order: Open-Meteo, which needs no key, for
// forecasts, conditions, history, air quality and place names; the
// National Weather Service, which needs no key, for alerts in the United
// States. A source with a key (P7-12) joins the list after them, or before
// them when the person puts their own first (Call.Keyed and
// Call.KeyedFirst). Every person's calls come from one address, so each
// source is counted for the whole install in the shared service ledger
// (internal/sharedservice), with a reserve; a source that is out is passed
// over to the next, and with none left the answer says when weather is
// expected back. Answers are cached for the whole install by source,
// rounded coordinates, kind, input and units, so two people asking about
// one place make one call.
//
// The package reaches no person's record and reads no setting: the
// connector (internal/connectors, weather.go) hands it the person's units,
// the coordinates already rounded to their location.decimals, the ledger and
// the install's options. docs/architecture/weather.md is the whole of it.
package weather

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jonathanmkosar/keystone/internal/sharedservice"
)

// Kind is what a call asks for.
type Kind string

const (
	Forecast   Kind = "forecast"
	Current    Kind = "current"
	History    Kind = "history"
	AirQuality Kind = "air_quality"
	Alerts     Kind = "alerts"
	// Geocode turns a place's name into coordinates. It is no tool of its
	// own: the tools use it for a place they are given.
	Geocode Kind = "geocode"
)

// The units an answer is written in: the person's weather.units.
const (
	Metric   = "metric"
	Imperial = "imperial"
)

// The ledger's names for the sources with no key.
const (
	ServiceOpenMeteo = "weather.openmeteo"
	ServiceNWS       = "weather.nws"
)

// Point is a place's coordinates, rounded to Decimals places. Nothing more
// exact leaves Keystone: every address a source is sent is written from a
// Point with exactly its decimals.
type Point struct {
	Latitude  float64
	Longitude float64
	Decimals  int
}

// The fewest and most decimals a Point keeps, as location.decimals allows.
const (
	MinDecimals = 1
	MaxDecimals = 4
)

// Round is a position rounded to decimals places (held between MinDecimals
// and MaxDecimals), with no negative zero.
func Round(lat, lon float64, decimals int) Point {
	d := max(MinDecimals, min(MaxDecimals, decimals))
	return Point{Latitude: roundTo(lat, d), Longitude: roundTo(lon, d), Decimals: d}
}

func roundTo(v float64, decimals int) float64 {
	p := math.Pow10(decimals)
	r := math.Round(v*p) / p
	if r == 0 {
		return 0
	}
	return r
}

// Lat and Lon are the coordinates as a source is sent them: exactly the
// point's decimals.
func (p Point) Lat() string { return strconv.FormatFloat(p.Latitude, 'f', p.Decimals, 64) }
func (p Point) Lon() string { return strconv.FormatFloat(p.Longitude, 'f', p.Decimals, 64) }

// Distance says about how far a point may be from where it was read.
func (p Point) Distance() string {
	switch p.Decimals {
	case 1:
		return "11 km"
	case 2:
		return "1 km"
	case 3:
		return "110 m"
	}
	return "11 m"
}

// Query is one thing asked of a source.
type Query struct {
	Kind Kind
	// At is where, already rounded. Unused for Geocode.
	At Point
	// Units is Metric or Imperial.
	Units string
	// Days and Hourly are a forecast's; Hours is how many hours an hourly
	// forecast gives.
	Days   int
	Hourly bool
	Hours  int
	// Start and End are a history's dates, as 2006-01-02.
	Start, End string
	// Place is the name Geocode looks for.
	Place string
	// Country is the country code geocoding gave for the place, when it was
	// found that way; empty when it is not known.
	Country string
}

// cacheKey names an answer in the cache: the source, the kind, the rounded
// coordinates, the units and the input.
func (q Query) cacheKey(source string) string {
	if q.Kind == Geocode {
		return source + "|geocode|" + strings.ToLower(strings.Join(strings.Fields(q.Place), " "))
	}
	k := fmt.Sprintf("%s|%s|%s,%s|%s", source, q.Kind, q.At.Lat(), q.At.Lon(), q.Units)
	switch q.Kind {
	case Forecast:
		k += fmt.Sprintf("|%d|%t|%d", q.Days, q.Hourly, q.Hours)
	case History:
		k += "|" + q.Start + "|" + q.End
	}
	return k
}

// Source is one weather service, in the order the tools try them.
type Source struct {
	// ID names it in the cache, such as openmeteo; Label in words, such as
	// Open-Meteo.
	ID, Label string
	// Attribution is the line every answer it gives ends with.
	Attribution string
	// Service is its name in the shared service ledger, and Limits and
	// ReservePercent what the ledger holds it to.
	Service        string
	Limits         sharedservice.Limits
	ReservePercent int
	// KeyPrint is a fingerprint of its key, so a refused key that was
	// changed is seen (P7-12). Empty for a source with no key.
	KeyPrint string
	// Kinds are what it answers.
	Kinds []Kind
	// Fetch asks it. An error that is a *Failed says how it went.
	Fetch func(ctx context.Context, hc *http.Client, q Query) (Answer, error)
}

// Can says the source answers a kind.
func (s Source) Can(k Kind) bool { return slices.Contains(s.Kinds, k) }

// Failed is a source's answer that is not a result.
type Failed struct {
	// Outcome is how the call went, for the ledger.
	Outcome sharedservice.Outcome
	// Answered says the source took the call and refused what was asked,
	// such as a date it has no data for: no other source is tried, and the
	// reason goes to the model.
	Answered bool
	// Status is the HTTP status, when there was one.
	Status int
	// Reason is in words, and names no address.
	Reason string
}

func (f *Failed) Error() string { return f.Reason }

// Unavailable is a call no source could answer: each was out or failed.
type Unavailable struct {
	Notes []string
	// Back is the soonest a source that is out is expected back; zero when
	// that is not known.
	Back time.Time
}

func (u *Unavailable) Error() string {
	s := "Weather is not available now: " + strings.Join(u.Notes, "; ") + "."
	if u.Back.IsZero() {
		return s + " When it is back is not known."
	}
	return s + " Weather is expected back at " + u.Back.UTC().Format("15:04 UTC on 2 January 2006") + "."
}

// ErrNoSource is a kind no source in the list answers.
var ErrNoSource = errors.New("no weather source on this install answers that")

// Service is what a call is made with: the install's options, the HTTP
// client every source is reached with, and the install's cache.
type Service struct {
	Options Options
	HTTP    *http.Client
	Cache   *Cache
}

// Defaults are the sources with no key, in the order they are tried.
func (s Service) Defaults() []Source {
	return []Source{s.openMeteo(), s.weatherService()}
}

// Call is one question asked for one person.
type Call struct {
	Query Query
	// Person is the id of the person asking, whose use the ledger counts.
	Person string
	// Ledger counts each call that reaches a source; nil counts nothing.
	Ledger *sharedservice.Ledger
	// Rules are how a source's state moves: the connectors.* settings. Each
	// source's own reserve replaces ReservePercent.
	Rules sharedservice.Rules
	// Now is the clock; zero is the time now.
	Now time.Time
	// Keyed are the person's and the admin's sources with a key (P7-12),
	// tried after the defaults, or before them when KeyedFirst.
	Keyed      []Source
	KeyedFirst bool
	// Logf logs what does not stop the call. Nil logs nothing.
	Logf func(format string, args ...any)
}

func (c Call) sources(defaults []Source) []Source {
	if c.KeyedFirst {
		return append(append([]Source{}, c.Keyed...), defaults...)
	}
	return append(append([]Source{}, defaults...), c.Keyed...)
}

func (c Call) logf(format string, args ...any) {
	if c.Logf != nil {
		c.Logf(format, args...)
	}
}

// Ask asks the sources in order for the call's query: an answer one has in
// the cache, then each that takes calls now. A source the ledger refuses,
// or one that cannot be reached, is passed over; one that refuses what was
// asked ends the call with its reason. With none left the error is an
// *Unavailable that says when weather is back.
func (s Service) Ask(ctx context.Context, c Call) (Answer, error) {
	q := c.Query
	now := c.Now
	if now.IsZero() {
		now = time.Now()
	}
	var srcs []Source
	for _, src := range c.sources(s.Defaults()) {
		if src.Can(q.Kind) {
			srcs = append(srcs, src)
		}
	}
	if len(srcs) == 0 {
		return Answer{}, ErrNoSource
	}
	ttl := s.Options.CacheFor
	if q.Kind == History || q.Kind == Geocode {
		ttl = s.Options.HistoryCacheFor
	}
	for _, src := range srcs {
		if a, ok := s.Cache.get(q.cacheKey(src.ID), now); ok {
			return a, nil
		}
	}
	var notes []string
	var back time.Time
	for _, src := range srcs {
		a, err := s.Cache.do(ctx, q.cacheKey(src.ID), now, ttl, func() (Answer, error) { return s.fetch(ctx, c, src, now) })
		if err == nil {
			return a, nil
		}
		if ctx.Err() != nil {
			return Answer{}, ctx.Err()
		}
		var f *Failed
		if errors.As(err, &f) && f.Answered {
			return Answer{}, fmt.Errorf("%s refused it: %s", src.Label, f.Reason)
		}
		var cl *sharedservice.Closed
		if errors.As(err, &cl) {
			if !cl.Back.IsZero() && (back.IsZero() || cl.Back.Before(back)) {
				back = cl.Back
			}
			notes = append(notes, src.Label+" takes no calls now ("+cl.Error()+")")
			continue
		}
		notes = append(notes, src.Label+" could not answer ("+err.Error()+")")
	}
	return Answer{}, &Unavailable{Notes: notes, Back: back}
}

// fetch makes one call of a source: let through by the ledger, counted for
// the install and for the person, and its outcome moving the source's state.
func (s Service) fetch(ctx context.Context, c Call, src Source, now time.Time) (Answer, error) {
	var t *sharedservice.Ticket
	if c.Ledger != nil {
		rules := c.Rules
		rules.ReservePercent = src.ReservePercent
		var err error
		t, err = c.Ledger.Admit(ctx, sharedservice.Call{Service: src.Service, Person: c.Person, KeyPrint: src.KeyPrint, Limits: src.Limits, Rules: rules, Now: now})
		if err != nil {
			return Answer{}, err
		}
	}
	a, err := src.Fetch(ctx, s.HTTP, c.Query)
	if t != nil {
		if derr := t.Done(context.WithoutCancel(ctx), outcome(ctx, err), now); derr != nil {
			c.logf("weather: keeping the state of %s: %v", src.Service, derr)
		}
	}
	if err != nil {
		return Answer{}, err
	}
	a.Source = src.Label
	if a.Attribution == "" {
		a.Attribution = src.Attribution
	}
	a.Units = c.Query.Units
	return a, nil
}

// outcome is how a call went, for the ledger. A source that refused what
// was asked still answered; a call that was stopped says nothing.
func outcome(ctx context.Context, err error) sharedservice.Outcome {
	var f *Failed
	switch {
	case err == nil:
		return sharedservice.Outcome{Why: sharedservice.Answered}
	case ctx.Err() != nil:
		return sharedservice.Outcome{Why: sharedservice.Neutral}
	case errors.As(err, &f) && f.Answered:
		return sharedservice.Outcome{Why: sharedservice.Answered}
	case errors.As(err, &f):
		return f.Outcome
	}
	return sharedservice.Outcome{Why: sharedservice.Unavailable}
}

// Cache keeps answers for the whole install, in memory, until each is older
// than the time it was kept for, and makes callers asking the same thing at
// once share one call. A restart empties it.
type Cache struct {
	mu      sync.Mutex
	most    int
	entries map[string]entry
	flight  map[string]*flight
}

type entry struct {
	a     Answer
	until time.Time
}

type flight struct {
	done chan struct{}
	a    Answer
	err  error
}

// NewCache returns a cache that keeps at most most answers.
func NewCache(most int) *Cache {
	return &Cache{most: max(1, most), entries: map[string]entry{}, flight: map[string]*flight{}}
}

func (c *Cache) get(key string, now time.Time) (Answer, bool) {
	if c == nil {
		return Answer{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || !now.Before(e.until) {
		return Answer{}, false
	}
	return e.a, true
}

// do returns the answer kept under key, or waits for the call in flight for
// it, or makes the call with f and keeps what it answers for ttl.
func (c *Cache) do(ctx context.Context, key string, now time.Time, ttl time.Duration, f func() (Answer, error)) (Answer, error) {
	if c == nil {
		return f()
	}
	c.mu.Lock()
	if e, ok := c.entries[key]; ok && now.Before(e.until) {
		c.mu.Unlock()
		return e.a, nil
	}
	if fl, ok := c.flight[key]; ok {
		c.mu.Unlock()
		select {
		case <-fl.done:
			return fl.a, fl.err
		case <-ctx.Done():
			return Answer{}, ctx.Err()
		}
	}
	fl := &flight{done: make(chan struct{})}
	c.flight[key] = fl
	c.mu.Unlock()

	fl.a, fl.err = f()
	c.mu.Lock()
	delete(c.flight, key)
	if fl.err == nil && ttl > 0 {
		c.put(key, entry{a: fl.a, until: now.Add(ttl)}, now)
	}
	c.mu.Unlock()
	close(fl.done)
	return fl.a, fl.err
}

// put keeps an entry; the caller holds the lock. Entries past their time go
// first, then the one nearest its end, while the cache is full.
func (c *Cache) put(key string, e entry, now time.Time) {
	if _, ok := c.entries[key]; !ok && len(c.entries) >= c.most {
		for k, x := range c.entries {
			if !now.Before(x.until) {
				delete(c.entries, k)
			}
		}
		for len(c.entries) >= c.most {
			first := ""
			for k, x := range c.entries {
				if first == "" || x.until.Before(c.entries[first].until) {
					first = k
				}
			}
			delete(c.entries, first)
		}
	}
	c.entries[key] = e
}

// Len is how many answers the cache keeps.
func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}
