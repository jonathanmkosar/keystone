package views

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/settings"
)

// The five settings (settings/core.json).
const (
	// KeySet, KeyAdd and KeyRemove are the admin's, for one person: the
	// name of their set, and the views added to it and taken from it.
	KeySet    = "views.set"
	KeyAdd    = "views.add"
	KeyRemove = "views.remove"
	// KeyHidden and KeyOrder are the person's own: the views they have and
	// do not want drawn, and the order they want them in.
	KeyHidden = "views.hidden"
	KeyOrder  = "views.order"
)

// Keys are the five settings' keys.
var Keys = []string{KeySet, KeyAdd, KeyRemove, KeyHidden, KeyOrder}

// Given is what the admin has chosen for one person.
type Given struct {
	// Set is the name of the person's set.
	Set string
	// SetMissing says no set has that name now. The person then has the
	// always-on views and their additions, never everything.
	SetMissing bool
	// Add and Remove are the views added to the set and taken from it for
	// this person, as written, the ones that name no view left out.
	Add, Remove []string
}

// Person is one person's views.
type Person struct {
	Given
	// has is the views the person has.
	has map[string]bool
	// Hidden and Order are the person's own choices, the views that are
	// not theirs and the always-on ones left out of Hidden.
	Hidden []string
	Order  []string
}

// Has reports whether the person has a view. A view that is always on is
// had by everyone; an id that names no view by no one.
func (p Person) Has(id string) bool { return p.has[id] }

// Views returns the ids of the views the person has, in the shipped order.
func (p Person) Views() []string { return inOrder(p.has) }

// Lacks returns the ids of the views the person does not have, in the
// shipped order.
func (p Person) Lacks() []string {
	var out []string
	for _, v := range list {
		if !p.has[v.ID] {
			out = append(out, v.ID)
		}
	}
	return out
}

// Ordered returns the ids of the views the person has in the order they
// are drawn: the ones views.order names first, as it names them, then the
// rest in the shipped order.
func (p Person) Ordered() []string {
	var out []string
	for _, id := range p.Order {
		if p.has[id] && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	for _, id := range p.Views() {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// IsHidden reports whether the person hid a view they have.
func (p Person) IsHidden(id string) bool { return slices.Contains(p.Hidden, id) }

// Resolve works out a person's views from the install's sets and the five
// settings' values. It is the whole rule, and reads nothing:
//
//   - the views of the set named by views.set, or none when no set has
//     that name;
//   - with the views views.add names, and without those views.remove
//     names, which wins over both;
//   - with the always-on views, whatever was removed.
//
// A name that is no view's is passed over. views.hidden and views.order
// are then cut to the views the person has: they hide and reorder, and
// give nothing.
func Resolve(sets []Set, set, add, remove, hidden, order string) Person {
	p := Person{has: map[string]bool{}}
	p.Set = strings.TrimSpace(set)
	if p.Set == "" {
		p.Set = Full
	}
	if s, ok := FindSet(sets, p.Set); ok {
		for _, id := range s.Views {
			p.has[id] = true
		}
	} else {
		p.SetMissing = true
	}
	for _, id := range Names(add) {
		if Known(id) {
			p.Add = append(p.Add, id)
			p.has[id] = true
		}
	}
	for _, id := range Names(remove) {
		if Known(id) {
			p.Remove = append(p.Remove, id)
			delete(p.has, id)
		}
	}
	for _, v := range list {
		if v.Always {
			p.has[v.ID] = true
		}
	}
	for _, id := range Names(hidden) {
		if p.has[id] && !always(id) {
			p.Hidden = append(p.Hidden, id)
		}
	}
	for _, id := range Names(order) {
		if p.has[id] {
			p.Order = append(p.Order, id)
		}
	}
	return p
}

// CheckValue refuses a value for one of the three settings the admin sets
// that would not do what it says: a set that is not there, or a name that
// is no view's. The registry knows each as a string; this is the rest of
// the check, made where the admin's change is made. Any other key passes.
func CheckValue(sets []Set, key, value string) error {
	switch key {
	case KeySet:
		name := strings.TrimSpace(value)
		if _, ok := FindSet(sets, name); !ok {
			return fmt.Errorf("%w: %q", ErrNoSet, name)
		}
	case KeyAdd, KeyRemove, KeyHidden, KeyOrder:
		for _, id := range Names(value) {
			if !Known(id) {
				return fmt.Errorf("%w: %q is not a view", ErrBadSet, id)
			}
		}
	}
	return nil
}

var (
	regOnce sync.Once
	regKept []settings.Setting
	regErr  error
)

// registry is the settings registry, read once: tenantsettings asks
// settings.DefaultFor for a default in force, so an install value set since
// is still seen.
func registry() ([]settings.Setting, error) {
	regOnce.Do(func() {
		regKept, regErr = settings.Registry()
		if regErr != nil {
			return
		}
		for _, key := range Keys {
			if _, ok := settings.Lookup(regKept, key); !ok {
				regErr = fmt.Errorf("views: the %s setting is missing", key)
				return
			}
		}
	})
	return regKept, regErr
}

// For reads one person's views: the install's sets and the person's five
// settings.
func For(ctx context.Context, in *tenant.Install, s *tenant.Store) (Person, error) {
	reg, err := registry()
	if err != nil {
		return Person{}, err
	}
	val := map[string]string{}
	for _, key := range Keys {
		v, err := tenantsettings.Get(ctx, s, reg, key)
		if err != nil {
			return Person{}, fmt.Errorf("views: reading %s: %w", key, err)
		}
		val[key] = v
	}
	// A person on full with nothing taken away has every view, and the
	// install's own sets are not read for them.
	var sets []Set
	if name := strings.TrimSpace(val[KeySet]); name == "" || name == Full {
		sets = []Set{{Name: Full, Views: IDs(), Shipped: true, Fixed: true}}
	} else if sets, err = Sets(in); err != nil {
		return Person{}, err
	}
	return Resolve(sets, val[KeySet], val[KeyAdd], val[KeyRemove], val[KeyHidden], val[KeyOrder]), nil
}
