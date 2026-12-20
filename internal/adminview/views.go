package adminview

import (
	"context"
	"fmt"
	"strings"

	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/internal/views"
)

// Views and view sets (P15-04): the view list and the install's named
// sets, which are no one person's, and one person's views as the admin has
// given them. The sets are kept in keystone.json; a change to one is in the
// admin audit log with its old and new views, and in no person's log. A
// read of one person's views is in their log as a read. The admin gives
// and takes views with the person's tenant-admin settings views.set,
// views.add and views.remove (ChangePersonSetting), and never reads the
// person's own two, views.hidden and views.order.

// ViewInfo is one view as the admin's screens show it: what it is and what
// it covers.
type ViewInfo struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Parent string `json:"parent,omitempty"`
	// Screens, Routes and Tools are what a person without the view does
	// not get: the paths of its screens, its own API routes as method and
	// path, and its own tools by name or by kind.
	Screens []string `json:"screens"`
	Routes  []string `json:"routes"`
	Tools   []string `json:"tools"`
	// Always says the view is in every set and cannot be taken away.
	Always bool   `json:"always"`
	Note   string `json:"note"`
}

// ViewSets is the view list and every set.
type ViewSets struct {
	Views []ViewInfo  `json:"views"`
	Sets  []views.Set `json:"sets"`
}

func viewInfos() []ViewInfo {
	out := []ViewInfo{}
	for _, v := range views.List() {
		info := ViewInfo{ID: v.ID, Label: v.Label, Parent: v.Parent, Screens: v.Screens, Routes: []string{}, Tools: []string{}, Always: v.Always, Note: v.Note}
		if info.Screens == nil {
			info.Screens = []string{}
		}
		for _, r := range v.Routes {
			info.Routes = append(info.Routes, r.String())
		}
		info.Tools = append(info.Tools, v.Tools...)
		for _, k := range v.ToolKinds {
			info.Tools = append(info.Tools, "every "+k+" tool")
		}
		out = append(out, info)
	}
	return out
}

// ViewSets returns the view list and the install's sets. It reads no
// person.
func (v *View) ViewSets(a Asker) (ViewSets, error) {
	if _, err := v.check(a); err != nil {
		return ViewSets{}, err
	}
	sets, err := views.Sets(v.in)
	if err != nil {
		return ViewSets{}, err
	}
	return ViewSets{Views: viewInfos(), Sets: sets}, nil
}

// viewSetKey is the key a set's change is logged under.
func viewSetKey(name string) string { return tenant.ViewSetsField + "." + name }

// PutViewSet makes or changes one set. A name that is not a set's name, a
// view that is not one, and full are refused (views.ErrBadSet,
// ErrFixedSet) before anything is written. The change is in the admin log
// with the set's views before and after.
func (v *View) PutViewSet(ctx context.Context, a Asker, name string, ids []string) (ViewSets, Change, error) {
	acc, err := v.check(a)
	if err != nil {
		return ViewSets{}, Change{}, err
	}
	if err := views.CheckSet(name, ids); err != nil {
		return ViewSets{}, Change{}, err
	}
	c := Change{By: acc.Name, Key: viewSetKey(name), New: strings.Join(ids, ",")}
	err = v.logChange(ctx, a, &c, false, func() error {
		old, _, now, err := views.PutSet(v.in, name, ids)
		if err == nil {
			c.Old, c.New = strings.Join(old, ","), strings.Join(now, ",")
		}
		return err
	})
	return v.viewSetsAfter(a, c, err)
}

// RemoveViewSet removes one of the admin's own sets, or puts simple back
// as shipped. full, a shipped set that is as shipped, and a name that is no
// set's are refused (views.ErrFixedSet, ErrNoSet). A person still on a
// removed set has the always-on views and their additions until the admin
// chooses another. The change is in the admin log.
func (v *View) RemoveViewSet(ctx context.Context, a Asker, name string) (ViewSets, Change, error) {
	acc, err := v.check(a)
	if err != nil {
		return ViewSets{}, Change{}, err
	}
	sets, err := views.Sets(v.in)
	if err != nil {
		return ViewSets{}, Change{}, err
	}
	switch was, ok := views.FindSet(sets, name); {
	case !ok:
		return ViewSets{}, Change{}, fmt.Errorf("%w: %q", views.ErrNoSet, name)
	case was.Fixed || (was.Shipped && !was.Changed):
		return ViewSets{}, Change{}, fmt.Errorf("%w: %s is shipped with Keystone", views.ErrFixedSet, name)
	}
	c := Change{By: acc.Name, Key: viewSetKey(name)}
	err = v.logChange(ctx, a, &c, false, func() error {
		old, now, err := views.RemoveSet(v.in, name)
		if err == nil {
			c.Old, c.New = strings.Join(old, ","), strings.Join(now, ",")
		}
		return err
	})
	return v.viewSetsAfter(a, c, err)
}

func (v *View) viewSetsAfter(a Asker, c Change, err error) (ViewSets, Change, error) {
	if err != nil {
		return ViewSets{}, Change{}, err
	}
	after, err := v.ViewSets(a)
	return after, c, err
}

// PersonView is one view as it stands for one person.
type PersonView struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Parent string `json:"parent,omitempty"`
	Always bool   `json:"always"`
	// InSet says the person's set gives the view, and On that they have
	// it, once their additions and removals are counted.
	InSet bool `json:"in_set"`
	On    bool `json:"on"`
}

// PersonViews is what the admin has given one person.
type PersonViews struct {
	Person string `json:"person"`
	// Set is the name of their set, and SetMissing says no set has that
	// name now: they then have the always-on views and their additions.
	Set        string `json:"set"`
	SetMissing bool   `json:"set_missing"`
	// Add and Remove are the views added to the set and taken from it for
	// this person.
	Add    []string `json:"add"`
	Remove []string `json:"remove"`
	// Sets are the names of the sets to choose from.
	Sets  []string     `json:"sets"`
	Views []PersonView `json:"views"`
}

// PersonViews returns one person's views as the admin gave them: their
// set, what is added and taken away, and each view with whether the set
// gives it and whether they have it. Their own hiding and order are theirs
// and are not returned. Their log gets the read.
func (v *View) PersonViews(ctx context.Context, a Asker, id string) (PersonViews, error) {
	acc, err := v.check(a)
	if err != nil {
		return PersonViews{}, err
	}
	if err := v.person(id); err != nil {
		return PersonViews{}, err
	}
	sets, err := views.Sets(v.in)
	if err != nil {
		return PersonViews{}, err
	}
	out := PersonViews{Person: id, Add: []string{}, Remove: []string{}, Sets: []string{}, Views: []PersonView{}}
	for _, s := range sets {
		out.Sets = append(out.Sets, s.Name)
	}
	err = v.with(ctx, a, id, Touch{By: acc.Name, Read: []string{"views"}}, func(s *tenant.Store) error {
		p, err := views.For(ctx, v.in, s)
		if err != nil {
			return err
		}
		out.Set, out.SetMissing = p.Set, p.SetMissing
		out.Add, out.Remove = append(out.Add, p.Add...), append(out.Remove, p.Remove...)
		set, _ := views.FindSet(sets, p.Set)
		for _, vw := range views.List() {
			in := false
			for _, id := range set.Views {
				in = in || id == vw.ID
			}
			out.Views = append(out.Views, PersonView{ID: vw.ID, Label: vw.Label, Parent: vw.Parent, Always: vw.Always, InSet: in, On: p.Has(vw.ID)})
		}
		return nil
	})
	return out, err
}

// checkViewsValue refuses a value for views.set, views.add or views.remove
// that would not do what it says: a set that is not there, or a name that
// is no view's. Any other key passes.
func (v *View) checkViewsValue(key, value string) error {
	if key != views.KeySet && key != views.KeyAdd && key != views.KeyRemove {
		return nil
	}
	sets, err := views.Sets(v.in)
	if err != nil {
		return err
	}
	if err := views.CheckValue(sets, key, value); err != nil {
		return fmt.Errorf("%w: %w", tenantsettings.ErrBadValue, err)
	}
	return nil
}
