package web

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/settings"
)

// The candidates for one person (P7-09). A search tries three groups, each
// in the order web.strategy gives:
//
//  1. the person's own ready providers;
//  2. the admin's ready providers for that person;
//  3. the admin's ready general providers not switched off for them, by
//     the tenant-admin setting web.general_off.
//
// A provider for another person, and a general provider switched off for
// this one, are not theirs: never searched, never tested by their search,
// never named in their results, and never in what they are shown.

// KeyGeneralOff is the tenant-admin setting that lists, separated by
// commas, the general providers a person does not get.
const KeyGeneralOff = "web.general_off"

// The groups of the admin's providers, as a person is shown them.
const (
	// OfferPerson is one of the admin's providers for this person only.
	OfferPerson = "person"
	// OfferGeneral is one of the admin's general providers.
	OfferGeneral = "general"
)

// groupFor is the group, 0 to 2, a provider of pl is tried in for person,
// or -1 when it is not theirs. off are the general providers switched off
// for them; offUnread says they could not be read, and then no general
// provider is theirs.
func groupFor(pl place, p Provider, person string, off []string, offUnread bool) int {
	switch {
	case pl.group != GroupInstall:
		return 0
	case p.For == person && person != "" && person != ForEveryone:
		return 1
	case p.For == ForEveryone && !offUnread && !contains(off, p.Name):
		return 2
	}
	return -1
}

var (
	registryOnce sync.Once
	registry     []settings.Setting
	registryErr  error
)

func readRegistry() ([]settings.Setting, error) {
	registryOnce.Do(func() { registry, registryErr = settings.Registry() })
	return registry, registryErr
}

// GeneralOff returns the names of the general providers the admin switched
// off for the person whose store s is: their web.general_off.
func GeneralOff(ctx context.Context, s *tenant.Store) ([]string, error) {
	reg, err := readRegistry()
	if err != nil {
		return nil, err
	}
	v, err := tenantsettings.Get(ctx, s, reg, KeyGeneralOff)
	if err != nil {
		return nil, err
	}
	return splitNames(v), nil
}

// splitNames reads a list of provider names separated by commas.
func splitNames(v string) []string {
	var out []string
	for _, n := range strings.Split(v, ",") {
		if n = strings.TrimSpace(n); n != "" && !contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// SetGeneralOff switches off, for the person whose store s is, the general
// providers named, and switches the others back on. It is the admin's: A
// person → Web search (P7-08). Each name must be one of the general
// providers.
func (in *Install) SetGeneralOff(ctx context.Context, s *tenant.Store, names []string) error {
	list, err := in.place.list(ctx)
	if err != nil {
		return err
	}
	var general []string
	for _, p := range list {
		if p.For == ForEveryone {
			general = append(general, p.Name)
		}
	}
	var keep []string
	for _, n := range names {
		n = strings.TrimSpace(n)
		switch {
		case n == "" || contains(keep, n):
			continue
		case !contains(general, n):
			return fmt.Errorf("%s is not one of the general search providers", n)
		}
		keep = append(keep, n)
	}
	reg, err := readRegistry()
	if err != nil {
		return err
	}
	return tenantsettings.Set(ctx, s, reg, tenantsettings.Admin, KeyGeneralOff, strings.Join(keep, ","))
}

// Offer is one of the admin's providers as a person is shown it, by name
// only: in their Settings → Web search, below their own, and in their
// Operations (P7-08). It holds no kind, endpoint, key, key name, or
// whether a key is set, and no cost.
type Offer struct {
	Name string `json:"name"`
	// Group is "person", for this person only, or "general".
	Group string    `json:"group"`
	State StateName `json:"state"`
	// Until is when it comes back, when it is out of the rotation and that
	// is known.
	Until time.Time `json:"until,omitempty"`
	// TestDue is when its next soft test may run, when it is out or failing
	// (P7-08).
	TestDue time.Time `json:"test_due,omitzero"`
	// Left is what is left of its quota, when known. Shared by everyone who
	// uses a general provider.
	Left *int `json:"left,omitempty"`
	// Searches are this person's own searches of it this calendar month.
	Searches int `json:"searches"`
}

// Offered returns the admin's providers the person whose store s is gets,
// in the order a search tries them: those for them, then the general ones
// not switched off for them. Disabled providers are left out. If which
// general providers are switched off for them cannot be read, the error
// says so and nothing is returned.
func Offered(ctx context.Context, s *tenant.Store, in *Install) ([]Offer, error) {
	if in == nil {
		return nil, nil
	}
	off, err := GeneralOff(ctx, s)
	if err != nil {
		return nil, errors.New("which of the admin's search providers are switched off for this person could not be read")
	}
	views, err := in.List(ctx)
	if err != nil {
		return nil, err
	}
	person := s.TenantID()
	now := in.now()
	mine := map[string]int{}
	err = in.place.use(ctx, false, func(db *sql.DB) error {
		if db == nil {
			return nil
		}
		rows, err := db.QueryContext(ctx, "SELECT name, searches FROM search_person_counts WHERE person = ? AND month = ?", person, month(now))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			var n int
			if err := rows.Scan(&name, &n); err != nil {
				return err
			}
			mine[name] = n
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	var groups [2][]Offer
	for _, v := range views {
		gi := groupFor(in.place, v.Provider, person, off, false)
		if gi < 1 || !v.Enabled {
			continue
		}
		o := Offer{Name: v.Name, Group: OfferPerson, State: v.State, Until: v.Until, Left: v.Left, Searches: mine[v.Name]}
		o.TestDue = v.TestDue
		if gi == 2 {
			o.Group = OfferGeneral
		}
		groups[gi-1] = append(groups[gi-1], o)
	}
	return append(groups[0], groups[1]...), nil
}
