package views

import (
	"errors"
	"fmt"
	"regexp"
	"sort"

	"keystone/internal/tenant"
)

// The shipped sets.
const (
	// Full is every view. It is what a person has when no set was chosen
	// for them, it follows the view list as views are added, and it cannot
	// be changed or removed.
	Full = "full"
	// Simple is chat, projects, artifacts and general settings (answer A5,
	// assumed). An admin may change what it gives, and cannot remove it.
	Simple = "simple"
)

var simpleViews = []string{"chat", "projects", "artifacts", "settings.general"}

var (
	// ErrBadSet is a set that cannot be kept: a name that is not a set's
	// name, or a view that is not one.
	ErrBadSet = errors.New("views: not a view set")
	// ErrFixedSet is a change to full, or the removal of a shipped set.
	ErrFixedSet = errors.New("views: this set cannot be changed")
	// ErrNoSet is a name that is no set's.
	ErrNoSet = errors.New("views: no such view set")
)

var setName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// Set is one named set of views.
type Set struct {
	Name string `json:"name"`
	// Views are the ids of the views the set gives, in the shipped order,
	// the always-on views among them.
	Views []string `json:"views"`
	// Shipped says Keystone ships a set of this name. A shipped set cannot
	// be removed.
	Shipped bool `json:"shipped"`
	// Fixed says the set cannot be changed either: full.
	Fixed bool `json:"fixed"`
	// Changed says the install keeps its own list for a shipped set.
	Changed bool `json:"changed,omitempty"`
}

// tidy returns the views of a set as it is kept and answered: the ids that
// name a view, each once, with the always-on views, in the shipped order.
// Reading is forgiving, so a set written by a later version with a view
// this one does not know still gives the rest.
func tidy(ids []string) []string {
	has := map[string]bool{}
	for _, id := range ids {
		if Known(id) {
			has[id] = true
		}
	}
	for _, v := range list {
		if v.Always {
			has[v.ID] = true
		}
	}
	return inOrder(has)
}

// Sets returns every set the install has: full, simple, then the admin's
// own by name.
func Sets(in *tenant.Install) ([]Set, error) {
	kept, err := in.ViewSets()
	if err != nil {
		return nil, err
	}
	return setsOf(kept), nil
}

func setsOf(kept map[string][]string) []Set {
	simple := Set{Name: Simple, Views: tidy(simpleViews), Shipped: true}
	if ids, ok := kept[Simple]; ok {
		simple.Views, simple.Changed = tidy(ids), true
	}
	out := []Set{{Name: Full, Views: IDs(), Shipped: true, Fixed: true}, simple}
	var names []string
	for name := range kept {
		if name != Full && name != Simple && setName.MatchString(name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		out = append(out, Set{Name: name, Views: tidy(kept[name])})
	}
	return out
}

// FindSet returns the set of that name among sets.
func FindSet(sets []Set, name string) (Set, bool) {
	for _, s := range sets {
		if s.Name == name {
			return s, true
		}
	}
	return Set{}, false
}

// CheckSet refuses a set that cannot be kept: a name that is not lower-case
// letters, digits and hyphens starting with a letter, full, or an id that
// names no view. Writing is strict where reading is forgiving.
func CheckSet(name string, ids []string) error {
	switch {
	case !setName.MatchString(name):
		return fmt.Errorf("%w: a set's name is lower-case letters, digits and hyphens, starting with a letter, at most 32", ErrBadSet)
	case name == Full:
		return fmt.Errorf("%w: full is every view and stays so", ErrFixedSet)
	}
	for _, id := range ids {
		if !Known(id) {
			return fmt.Errorf("%w: %q is not a view", ErrBadSet, id)
		}
	}
	return nil
}

// PutSet makes or changes one set, and returns its views before, with
// whether it was there, and after.
func PutSet(in *tenant.Install, name string, ids []string) (old []string, had bool, now []string, err error) {
	if err := CheckSet(name, ids); err != nil {
		return nil, false, nil, err
	}
	now = tidy(ids)
	err = in.ChangeViewSets(func(kept map[string][]string) error {
		if was, ok := FindSet(setsOf(kept), name); ok {
			old, had = was.Views, true
		}
		kept[name] = now
		return nil
	})
	if err != nil {
		return nil, false, nil, err
	}
	return old, had, now, nil
}

// RemoveSet removes one of the admin's own sets, and returns the views it
// gave. A shipped set is not removed; simple, when the install changed it,
// goes back to what Keystone ships. A person still on a removed set has
// the always-on views and their own additions until the admin chooses
// another: a set that is gone gives nothing, never everything.
func RemoveSet(in *tenant.Install, name string) (old []string, now []string, err error) {
	if name == Full {
		return nil, nil, fmt.Errorf("%w: full is every view and stays so", ErrFixedSet)
	}
	err = in.ChangeViewSets(func(kept map[string][]string) error {
		was, ok := FindSet(setsOf(kept), name)
		switch {
		case !ok:
			return fmt.Errorf("%w: %q", ErrNoSet, name)
		case was.Shipped && !was.Changed:
			return fmt.Errorf("%w: %s is shipped with Keystone and is as shipped", ErrFixedSet, name)
		}
		old = was.Views
		delete(kept, name)
		if after, ok := FindSet(setsOf(kept), name); ok {
			now = after.Views
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return old, now, nil
}
