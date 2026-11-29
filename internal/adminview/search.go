package adminview

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// The admin's web search providers (P7-08): general ones, for everyone, and
// ones for one person, kept in data/admin/search.db with their keys in the
// install vault (P7-06, P7-09). This package cannot import the web tools
// (internal/tools/), so internal/app hands the view their functions over
// the plain types below (SearchOptions). A key is written and never read
// back. A change to a provider for one person is written in their own log,
// before and after, as a change of their settings is. A person's own
// providers reach the admin only as counts, read through with, so each
// person's log has the read.

// SearchEntry is one of the admin's providers as the admin sets it.
type SearchEntry struct {
	Name          string  `json:"name"`
	Kind          string  `json:"kind"`
	Endpoint      string  `json:"endpoint,omitempty"`
	MonthlyQuota  int     `json:"monthly_quota"`
	FreeQuota     int     `json:"free_quota"`
	Resets        string  `json:"resets,omitempty"`
	CostPerSearch float64 `json:"cost_per_search"`
	Enabled       bool    `json:"enabled"`
	// Trusted is a SearXNG's mark that its address may be off the home
	// network.
	Trusted bool `json:"trusted"`
	// For is everyone, or one person's id.
	For string `json:"for"`
}

// SearchStanding is where one of the admin's providers stands.
type SearchStanding struct {
	KindTitle string `json:"kind_title"`
	TakesKey  bool   `json:"takes_key"`
	// KeySet says a key is stored. The key itself is never returned.
	KeySet bool `json:"key_set"`
	// State is ready, cooling, out, failing or refused, with Why; Until is
	// when cooling ends or a known reset, and TestDue when the next soft
	// test may run.
	State   string    `json:"state"`
	Why     string    `json:"why,omitempty"`
	Until   time.Time `json:"until,omitzero"`
	TestDue time.Time `json:"test_due,omitzero"`
	// Left is what is left of the quota, when known, shared by everyone who
	// uses it, and LeftFrom where that comes from: provider or count.
	Left     *int   `json:"left,omitempty"`
	LeftFrom string `json:"left_from,omitempty"`
	// Searches and CostMicros are this calendar month's, everyone's, in UTC.
	Searches   int   `json:"searches"`
	CostMicros int64 `json:"cost_micros"`
}

// SearchKept is one of the admin's providers as the web tools keep it.
type SearchKept struct {
	SearchEntry
	SearchStanding
}

// SearchCount is searches and their cost.
type SearchCount struct {
	Searches   int   `json:"searches"`
	CostMicros int64 `json:"cost_micros"`
}

// SearchKind is one kind of provider, as the screens offer it.
type SearchKind struct {
	Name          string `json:"name"`
	Title         string `json:"title"`
	TakesKey      bool   `json:"takes_key"`
	NeedsEndpoint bool   `json:"needs_endpoint"`
}

// SearchChange is a change to one of the admin's providers. A field left
// nil stays as it is.
type SearchChange struct {
	Endpoint      *string  `json:"endpoint,omitempty"`
	MonthlyQuota  *int     `json:"monthly_quota,omitempty"`
	FreeQuota     *int     `json:"free_quota,omitempty"`
	Resets        *string  `json:"resets,omitempty"`
	CostPerSearch *float64 `json:"cost_per_search,omitempty"`
	Enabled       *bool    `json:"enabled,omitempty"`
	Trusted       *bool    `json:"trusted,omitempty"`
	// For is everyone, or one person's id.
	For *string `json:"for,omitempty"`
	// Key, when given, is stored in place of the one there, and never
	// returned.
	Key *string `json:"key,omitempty"`
}

// SearchOptions are the web tools' functions on the admin's providers,
// which internal/app hands the view (internal/app/search.go). Each refusal
// is an error errors.Is matches to ErrSearchBad, ErrSearchExists or
// ErrSearchNotFound, made with SearchRefusal.
type SearchOptions struct {
	List   func(ctx context.Context) ([]SearchKept, error)
	Add    func(ctx context.Context, e SearchEntry, key string) error
	Change func(ctx context.Context, name string, ch SearchChange) error
	Remove func(ctx context.Context, name string) error
	Order  func(ctx context.Context, names []string) error
	// PersonCounts is each provider's searches by person in the month of
	// the time given: name, then person's id.
	PersonCounts func(ctx context.Context, at time.Time) (map[string]map[string]SearchCount, error)
	// OwnCounts is a person's own providers: how many, and their searches
	// and cost in the month of the time given, all together.
	OwnCounts func(ctx context.Context, s *tenant.Store, at time.Time) (int, SearchCount, error)
	Kinds     func() []SearchKind
	// Now stands for the clock, for tests. Nil means time.Now.
	Now func() time.Time
}

// The kinds of refusal from the web tools' functions.
var (
	ErrSearchBad      = errors.New("adminview: the search provider's entry is not right")
	ErrSearchExists   = errors.New("adminview: a search provider has that name")
	ErrSearchNotFound = errors.New("adminview: the admin has no search provider of that name")
)

type searchRefusal struct {
	kind  error
	words string
}

func (r searchRefusal) Error() string        { return r.words }
func (r searchRefusal) Is(target error) bool { return target == r.kind }

// SearchRefusal is a refusal of one of those kinds, in its own words.
func SearchRefusal(kind error, words string) error { return searchRefusal{kind: kind, words: words} }

// Search is the view of the admin's web search providers.
type Search struct {
	v *View
	o SearchOptions
}

// NewSearch returns the view of the admin's search providers of an install.
func NewSearch(in *tenant.Install, o SearchOptions) *Search {
	return &Search{v: New(in), o: o}
}

func (s *Search) now() time.Time {
	if s.o.Now != nil {
		return s.o.Now()
	}
	return time.Now()
}

func (s *Search) ready() error {
	if s.o.List == nil || s.o.Add == nil || s.o.Change == nil || s.o.Remove == nil || s.o.Order == nil || s.o.PersonCounts == nil || s.o.OwnCounts == nil {
		return ErrNotReady
	}
	return nil
}

// SearchUse is one person's searches of one of the admin's providers this
// month.
type SearchUse struct {
	Person     string `json:"person"`
	Name       string `json:"name,omitempty"`
	Searches   int    `json:"searches"`
	CostMicros int64  `json:"cost_micros"`
}

// AdminSearchProvider is one of the admin's providers as the admin sees it:
// its entry, whether its key is stored (never the key), where it stands,
// and each person's searches of it this month.
type AdminSearchProvider struct {
	// The entry, as SearchEntry has it.
	Name          string  `json:"name"`
	Kind          string  `json:"kind"`
	Endpoint      string  `json:"endpoint,omitempty"`
	MonthlyQuota  int     `json:"monthly_quota"`
	FreeQuota     int     `json:"free_quota"`
	Resets        string  `json:"resets,omitempty"`
	CostPerSearch float64 `json:"cost_per_search"`
	Enabled       bool    `json:"enabled"`
	Trusted       bool    `json:"trusted"`
	For           string  `json:"for"`
	// Where it stands, as SearchStanding has it. Never the key.
	KindTitle  string    `json:"kind_title"`
	TakesKey   bool      `json:"takes_key"`
	KeySet     bool      `json:"key_set"`
	State      string    `json:"state"`
	Why        string    `json:"why,omitempty"`
	Until      time.Time `json:"until,omitzero"`
	TestDue    time.Time `json:"test_due,omitzero"`
	Left       *int      `json:"left,omitempty"`
	LeftFrom   string    `json:"left_from,omitempty"`
	Searches   int       `json:"searches"`
	CostMicros int64     `json:"cost_micros"`
	// ForName is the name of the person it is for.
	ForName string `json:"for_name,omitempty"`
	// Gone says the person it is for is no longer on this install: nobody
	// searches it, and it stays, with its key, until the admin removes it.
	Gone bool        `json:"gone,omitempty"`
	Use  []SearchUse `json:"use"`
}

// SearchList is every one of the admin's providers, in the order a search
// tries them within each group, and the kinds the admin may add.
type SearchList struct {
	Providers []AdminSearchProvider `json:"providers"`
	Kinds     []SearchKind          `json:"kinds"`
	// People are the people on the install, by id and name, whom a
	// provider may be for.
	People []SearchPerson `json:"people"`
}

// SearchPerson is one person a provider may be for.
type SearchPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (s *Search) names() map[string]string {
	out := map[string]string{}
	for _, t := range s.v.in.Tenants() {
		out[t.ID] = t.Name
	}
	return out
}

func (s *Search) rows(ctx context.Context) ([]AdminSearchProvider, error) {
	kept, err := s.o.List(ctx)
	if err != nil {
		return nil, err
	}
	counts, err := s.o.PersonCounts(ctx, s.now())
	if err != nil {
		return nil, err
	}
	names := s.names()
	out := []AdminSearchProvider{}
	for _, k := range kept {
		row := AdminSearchProvider{Name: k.Name, Kind: k.Kind, Endpoint: k.Endpoint, MonthlyQuota: k.MonthlyQuota, FreeQuota: k.FreeQuota, Resets: k.Resets,
			CostPerSearch: k.CostPerSearch, Enabled: k.Enabled, Trusted: k.Trusted, For: k.For,
			KindTitle: k.KindTitle, TakesKey: k.TakesKey, KeySet: k.KeySet, State: k.State, Why: k.Why, Until: k.Until, TestDue: k.TestDue,
			Left: k.Left, LeftFrom: k.LeftFrom, Searches: k.Searches, CostMicros: k.CostMicros, Use: []SearchUse{}}
		if k.For != SearchForEveryone {
			name, ok := names[k.For]
			row.ForName, row.Gone = name, !ok
		}
		for person, c := range counts[k.Name] {
			row.Use = append(row.Use, SearchUse{Person: person, Name: names[person], Searches: c.Searches, CostMicros: c.CostMicros})
		}
		sort.Slice(row.Use, func(i, j int) bool {
			if row.Use[i].Name != row.Use[j].Name {
				return row.Use[i].Name < row.Use[j].Name
			}
			return row.Use[i].Person < row.Use[j].Person
		})
		out = append(out, row)
	}
	return out, nil
}

// SearchForEveryone is SearchEntry.For of a general provider.
const SearchForEveryone = "everyone"

// List returns every one of the admin's providers, general and for one
// person, with where each stands.
func (s *Search) List(ctx context.Context, a Asker) (SearchList, error) {
	if _, err := s.v.check(a); err != nil {
		return SearchList{}, err
	}
	if err := s.ready(); err != nil {
		return SearchList{}, err
	}
	rows, err := s.rows(ctx)
	if err != nil {
		return SearchList{}, err
	}
	kinds := []SearchKind{}
	if s.o.Kinds != nil {
		kinds = s.o.Kinds()
	}
	people := []SearchPerson{}
	for _, t := range s.v.in.Tenants() {
		people = append(people, SearchPerson{ID: t.ID, Name: t.Name})
	}
	return SearchList{Providers: rows, Kinds: kinds, People: people}, nil
}

func (s *Search) one(ctx context.Context, name string) (AdminSearchProvider, error) {
	rows, err := s.rows(ctx)
	if err != nil {
		return AdminSearchProvider{}, err
	}
	for _, r := range rows {
		if r.Name == name {
			return r, nil
		}
	}
	return AdminSearchProvider{}, SearchRefusal(ErrSearchNotFound, "the admin has no search provider named "+name)
}

// touchFor writes a change of a provider for one person in their log,
// around f. A general provider's change, and one for a person who is gone,
// is in the admin's log alone, through the door.
func (s *Search) touchFor(ctx context.Context, a Asker, by, person, name, what string, f func() error) error {
	if person == "" || person == SearchForEveryone || !s.v.known(person) {
		return f()
	}
	return s.v.with(ctx, a, person, Touch{By: by, Key: "search provider " + name, New: what}, func(*tenant.Store) error { return f() })
}

// Add adds one of the admin's providers, for everyone or one person, with
// its key when one is given.
func (s *Search) Add(ctx context.Context, a Asker, e SearchEntry, key string) (AdminSearchProvider, error) {
	acc, err := s.v.check(a)
	if err != nil {
		return AdminSearchProvider{}, err
	}
	if err := s.ready(); err != nil {
		return AdminSearchProvider{}, err
	}
	e.Name, e.For = strings.TrimSpace(e.Name), strings.TrimSpace(e.For)
	if e.For == "" {
		e.For = SearchForEveryone
	}
	if err := s.touchFor(ctx, a, acc.Name, e.For, e.Name, "added", func() error { return s.o.Add(ctx, e, key) }); err != nil {
		return AdminSearchProvider{}, err
	}
	return s.one(ctx, e.Name)
}

// describeSearch names what a change changes, for the person's log: never a
// key or an address.
func describeSearch(old AdminSearchProvider, ch SearchChange) string {
	var parts []string
	if ch.For != nil && strings.TrimSpace(*ch.For) != old.For {
		parts = append(parts, "for "+strings.TrimSpace(*ch.For))
	}
	if ch.Enabled != nil && *ch.Enabled != old.Enabled {
		parts = append(parts, fmt.Sprintf("enabled %t", *ch.Enabled))
	}
	if ch.MonthlyQuota != nil || ch.FreeQuota != nil || ch.Resets != nil {
		parts = append(parts, "quota")
	}
	if ch.CostPerSearch != nil {
		parts = append(parts, "cost")
	}
	if ch.Endpoint != nil || ch.Trusted != nil {
		parts = append(parts, "address")
	}
	if ch.Key != nil {
		parts = append(parts, "key")
	}
	if len(parts) == 0 {
		return "changed"
	}
	return "changed: " + strings.Join(parts, ", ")
}

// Change changes one of the admin's providers: its entry, who it is for,
// or its key. The person it was for, and the one it is for now, each see
// it in their own log.
func (s *Search) Change(ctx context.Context, a Asker, name string, ch SearchChange) (AdminSearchProvider, error) {
	acc, err := s.v.check(a)
	if err != nil {
		return AdminSearchProvider{}, err
	}
	if err := s.ready(); err != nil {
		return AdminSearchProvider{}, err
	}
	old, err := s.one(ctx, name)
	if err != nil {
		return AdminSearchProvider{}, err
	}
	what := describeSearch(old, ch)
	run := func() error { return s.o.Change(ctx, name, ch) }
	people := []string{old.For}
	if ch.For != nil && strings.TrimSpace(*ch.For) != old.For {
		people = append(people, strings.TrimSpace(*ch.For))
	}
	for _, p := range people {
		next, person := run, p
		run = func() error { return s.touchFor(ctx, a, acc.Name, person, name, what, next) }
	}
	if err := run(); err != nil {
		return AdminSearchProvider{}, err
	}
	return s.one(ctx, name)
}

// Remove removes one of the admin's providers, its state and its key. Its
// counts stay, as a record. A provider for a person who is gone is removed
// so: never by itself when the person goes.
func (s *Search) Remove(ctx context.Context, a Asker, name string) error {
	acc, err := s.v.check(a)
	if err != nil {
		return err
	}
	if err := s.ready(); err != nil {
		return err
	}
	old, err := s.one(ctx, name)
	if err != nil {
		return err
	}
	return s.touchFor(ctx, a, acc.Name, old.For, name, "removed", func() error { return s.o.Remove(ctx, name) })
}

// Order orders the admin's providers named: they take the places they held,
// in the order given, and the rest stay where they are.
func (s *Search) Order(ctx context.Context, a Asker, names []string) (SearchList, error) {
	if _, err := s.v.check(a); err != nil {
		return SearchList{}, err
	}
	if err := s.ready(); err != nil {
		return SearchList{}, err
	}
	if err := s.o.Order(ctx, names); err != nil {
		return SearchList{}, err
	}
	return s.List(ctx, a)
}

// ProviderUse is one person's searches of one of the admin's providers
// this month.
type ProviderUse struct {
	Provider   string `json:"provider"`
	Searches   int    `json:"searches"`
	CostMicros int64  `json:"cost_micros"`
}

// PersonSearchUse is one person's web search this month: their own
// providers only as counts, and their searches of each of the admin's.
type PersonSearchUse struct {
	Person string `json:"person"`
	Name   string `json:"name"`
	// OwnProviders is how many providers of their own they have, and Own
	// their searches and cost of them all together.
	OwnProviders int         `json:"own_providers"`
	Own          SearchCount `json:"own"`
	// Admin is their searches of each of the admin's providers.
	Admin []ProviderUse `json:"admin"`
	// Problem says their own counts could not be read.
	Problem string `json:"problem,omitempty"`
}

// Use returns each person's web search this month. Each person's log gets
// the read of their own counts.
func (s *Search) Use(ctx context.Context, a Asker) ([]PersonSearchUse, error) {
	acc, err := s.v.check(a)
	if err != nil {
		return nil, err
	}
	if err := s.ready(); err != nil {
		return nil, err
	}
	now := s.now()
	counts, err := s.o.PersonCounts(ctx, now)
	if err != nil {
		return nil, err
	}
	out := []PersonSearchUse{}
	for _, t := range s.v.in.Tenants() {
		u := PersonSearchUse{Person: t.ID, Name: t.Name, Admin: []ProviderUse{}}
		err := s.v.with(ctx, a, t.ID, Touch{By: acc.Name, Read: []string{"search_counts"}}, func(st *tenant.Store) (err error) {
			u.OwnProviders, u.Own, err = s.o.OwnCounts(ctx, st, now)
			return err
		})
		if err != nil {
			u.Problem = "their own search counts could not be read"
		}
		for provider, byPerson := range counts {
			if c, ok := byPerson[t.ID]; ok {
				u.Admin = append(u.Admin, ProviderUse{Provider: provider, Searches: c.Searches, CostMicros: c.CostMicros})
			}
		}
		sort.Slice(u.Admin, func(i, j int) bool { return u.Admin[i].Provider < u.Admin[j].Provider })
		out = append(out, u)
	}
	return out, nil
}
