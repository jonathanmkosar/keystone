package web

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// What the screens do with providers (P7-08): add, change, store a key,
// remove and order, each checked first, so a refusal is told apart from a
// write that failed. A person's routes (routes.go) use these on their own
// providers; internal/app hands the same functions on the install's to the
// admin's view, which cannot import this package. No function here returns
// a key.

// The kinds of refusal. errors.Is matches a refusal to its kind, and its
// text is the refusal's own words.
var (
	// ErrBad is an entry or a change that does not pass its checks.
	ErrBad = errors.New("the search provider's entry is not right")
	// ErrExists is a name that is taken.
	ErrExists = errors.New("a search provider has that name")
	// ErrNotFound is a name that is not one of the set's providers.
	ErrNotFound = errors.New("there is no search provider of that name")
)

type entryRefusal struct {
	kind  error
	words string
}

func (r entryRefusal) Error() string        { return r.words }
func (r entryRefusal) Is(target error) bool { return target == r.kind }

func refuse(kind error, err error) error { return entryRefusal{kind: kind, words: err.Error()} }

// KindRow is one kind of provider, as the screens offer it.
type KindRow struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	// TakesKey says an entry of this kind has a key.
	TakesKey bool `json:"takes_key"`
	// NeedsEndpoint says an entry of this kind names its own address: it
	// has no default.
	NeedsEndpoint bool `json:"needs_endpoint"`
}

// KindRows lists the kinds in this build, in the spec's order.
func KindRows() []KindRow {
	out := []KindRow{}
	for _, name := range Kinds {
		k, ok := kinds[name]
		if !ok {
			continue
		}
		out = append(out, KindRow{Name: k.Name, Title: k.Title, TakesKey: !k.NoKey, NeedsEndpoint: k.Name == KindSearXNG})
	}
	return out
}

// KindTitle is a kind's name as a person reads it, such as Tavily.
func KindTitle(kind string) string {
	if k, ok := kinds[kind]; ok {
		return k.Title
	}
	return kind
}

// TakesKey says whether a provider of this kind has a key.
func TakesKey(kind string) bool {
	k, ok := kinds[kind]
	return ok && !k.NoKey
}

// AddEntry checks a new provider and keeps it, last in the order, with its
// key when one is given. A refusal is ErrBad or ErrExists; any other error
// is a write that failed.
func (ps *Providers) AddEntry(ctx context.Context, p Provider, key string) error {
	p.Name, p.Endpoint = strings.TrimSpace(p.Name), strings.TrimSpace(p.Endpoint)
	check := p
	check.Key = ""
	if TakesKey(p.Kind) {
		check.Key = KeyFor(p.Name)
	}
	if err := check.Check(); err != nil {
		return refuse(ErrBad, err)
	}
	if err := ps.checkTrusted(check); err != nil {
		return refuse(ErrBad, err)
	}
	if _, err := ps.checkFor(check); err != nil {
		return refuse(ErrBad, err)
	}
	if strings.TrimSpace(key) != "" && check.Key == "" {
		return refuse(ErrBad, fmt.Errorf("a %s provider takes no key", KindTitle(p.Kind)))
	}
	have, err := names(ps.place.list(ctx))
	if err != nil {
		return err
	}
	if contains(have, p.Name) {
		return refuse(ErrExists, fmt.Errorf("there is already a search provider named %s", p.Name))
	}
	if ps.others != nil {
		taken, err := ps.others(ctx)
		if err != nil {
			return err
		}
		if contains(taken, p.Name) {
			return refuse(ErrExists, fmt.Errorf("the name %s is taken by another search provider", p.Name))
		}
	}
	p.Key = ""
	return ps.Add(ctx, p, key)
}

// Get returns one provider as the screens show it. A name that is not one
// of the set's is ErrNotFound.
func (ps *Providers) Get(ctx context.Context, name string) (View, error) {
	list, err := ps.List(ctx)
	if err != nil {
		return View{}, err
	}
	for _, v := range list {
		if v.Name == name {
			return v, nil
		}
	}
	return View{}, refuse(ErrNotFound, fmt.Errorf("there is no search provider named %s", name))
}

// Change is a change to one provider from a screen. A field left nil stays
// as it is. Trusted and For are the admin's alone; a person's own provider
// refuses them.
type Change struct {
	Endpoint      *string
	MonthlyQuota  *int
	FreeQuota     *int
	Resets        *string
	CostPerSearch *float64
	Enabled       *bool
	Trusted       *bool
	// For is everyone, or one person's id. Empty is everyone.
	For *string
	// Key, when given, is stored in place of the one there.
	Key *string
}

// entry says whether the change changes the entry, not only the key.
func (ch Change) entry() bool {
	return ch.Endpoint != nil || ch.MonthlyQuota != nil || ch.FreeQuota != nil || ch.Resets != nil || ch.CostPerSearch != nil ||
		ch.Enabled != nil || ch.Trusted != nil || ch.For != nil
}

// ChangeEntry changes one provider: its entry, its key, or both. A refusal
// is ErrNotFound or ErrBad; any other error is a write that failed.
func (ps *Providers) ChangeEntry(ctx context.Context, name string, ch Change) error {
	v, err := ps.Get(ctx, name)
	if err != nil {
		return err
	}
	p := v.Provider
	if ch.entry() {
		if ch.Endpoint != nil {
			p.Endpoint = strings.TrimSpace(*ch.Endpoint)
		}
		if ch.MonthlyQuota != nil {
			p.MonthlyQuota = *ch.MonthlyQuota
		}
		if ch.FreeQuota != nil {
			p.FreeQuota = *ch.FreeQuota
		}
		if ch.Resets != nil {
			p.Resets = strings.TrimSpace(*ch.Resets)
		}
		if ch.CostPerSearch != nil {
			p.CostPerSearch = *ch.CostPerSearch
		}
		if ch.Enabled != nil {
			p.Enabled = *ch.Enabled
		}
		if ch.Trusted != nil {
			p.Trusted = *ch.Trusted
		}
		if ch.For != nil {
			if p.For = strings.TrimSpace(*ch.For); p.For == "" && ps.place.group == GroupInstall {
				p.For = ForEveryone
			}
		}
		if err := p.Check(); err != nil {
			return refuse(ErrBad, err)
		}
		if err := ps.checkTrusted(p); err != nil {
			return refuse(ErrBad, err)
		}
		if _, err := ps.checkFor(p); err != nil {
			return refuse(ErrBad, err)
		}
		if err := ps.Update(ctx, p); err != nil {
			return err
		}
	}
	if ch.Key != nil {
		switch {
		case p.Key == "":
			return refuse(ErrBad, fmt.Errorf("a %s provider takes no key", KindTitle(p.Kind)))
		case strings.TrimSpace(*ch.Key) == "":
			return refuse(ErrBad, errors.New("a key cannot be empty"))
		}
		return ps.SetKey(ctx, name, *ch.Key)
	}
	return nil
}

// RemoveEntry removes one provider, its state, and its key when it is kept
// as search.<name>. A name that is not one of the set's is ErrNotFound.
func (ps *Providers) RemoveEntry(ctx context.Context, name string) error {
	if _, err := ps.Get(ctx, name); err != nil {
		return err
	}
	return ps.Remove(ctx, name)
}

// OrderEntries puts the providers named in the order given, each in one of
// the places those providers held, and leaves the others where they are:
// so the admin orders the general providers, or one person's, without
// moving the rest, and a list of every provider is a plain order. Each name
// must be one of the set's, once.
func (ps *Providers) OrderEntries(ctx context.Context, order []string) error {
	all, err := names(ps.place.list(ctx))
	if err != nil {
		return err
	}
	given := map[string]bool{}
	for _, n := range order {
		if !contains(all, n) || given[n] {
			return refuse(ErrBad, errors.New("the order names each search provider once, and only the set's own"))
		}
		given[n] = true
	}
	if len(order) == 0 {
		return nil
	}
	full := make([]string, len(all))
	next := 0
	for i, n := range all {
		if given[n] {
			full[i] = order[next]
			next++
		} else {
			full[i] = n
		}
	}
	return ps.Order(ctx, full)
}

// OwnCounts is a person's own providers: how many they have, and their
// searches and cost in the month of the time given, all together. The
// admin sees a person's own only so, as counts, never by name or key.
func OwnCounts(ctx context.Context, s *tenant.Store, at time.Time) (providers int, total Count, err error) {
	pl := own(s)
	list, err := pl.list(ctx)
	if err != nil {
		return 0, Count{}, err
	}
	counts, err := pl.counts(ctx, at)
	if err != nil {
		return 0, Count{}, err
	}
	for _, c := range counts {
		total.Searches += c.Searches
		total.CostMicros += c.CostMicros
	}
	return len(list), total, nil
}
