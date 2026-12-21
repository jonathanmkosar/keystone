// Package viewsapi is the route a signed-in person reads their own views
// from (P15-04): GET /api/v1/me/views. The side menu and every submenu are
// drawn from its answer. What a view is, and who has which, is
// internal/views'; the admin's routes for the sets and for one person are
// internal/adminapi's. docs/architecture/views.md describes all of it.
package viewsapi

import (
	"net/http"

	"keystone/internal/api"
	"keystone/internal/tenant"
	"keystone/internal/views"
)

// Options are what the route is made with.
type Options struct {
	// Install is the data folder, whose keystone.json holds the view sets.
	Install *tenant.Install
	// Log is the server's own log. Nil means none.
	Log *api.Log
}

// View is one view the person has.
type View struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Parent is the view whose menu this one is drawn in. Empty means the
	// side menu.
	Parent string `json:"parent,omitempty"`
	// Screens are the paths of the web interface that are the view's own.
	Screens []string `json:"screens"`
	// Always says the view cannot be taken away or hidden.
	Always bool `json:"always"`
	// Hidden says the person hid it (views.hidden): it is left out of
	// their menus, and still theirs.
	Hidden bool `json:"hidden"`
}

// Lacked is one view the person does not have: enough for a screen to say
// that it is not theirs, and nothing of what it holds.
type Lacked struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Screens []string `json:"screens"`
}

// Reply answers GET /api/v1/me/views.
type Reply struct {
	// Set is the name of the view set the person is on.
	Set string `json:"set"`
	// Views are the views the person has, in the order their menus draw
	// them: their own order (views.order) first, then Keystone's.
	Views []View `json:"views"`
	// Off are the views the person does not have, in Keystone's order.
	// Their routes answer 403 view_off and their tools are not offered.
	Off []Lacked `json:"off"`
}

// ReplyFor is the answer for one person's views.
func ReplyFor(p views.Person) Reply {
	out := Reply{Set: p.Set, Views: []View{}, Off: []Lacked{}}
	for _, id := range p.Ordered() {
		v, _ := views.Get(id)
		out.Views = append(out.Views, View{ID: v.ID, Label: v.Label, Parent: v.Parent, Screens: screens(v), Always: v.Always, Hidden: p.IsHidden(id)})
	}
	for _, id := range p.Lacks() {
		v, _ := views.Get(id)
		out.Off = append(out.Off, Lacked{ID: v.ID, Label: v.Label, Screens: screens(v)})
	}
	return out
}

func screens(v views.View) []string {
	if v.Screens == nil {
		return []string{}
	}
	return v.Screens
}

// Routes returns the person's own route. It is open to every person: it is
// no view's own, so a person with the fewest views can still read which
// they have.
func Routes(o Options) []api.Route {
	return []api.Route{{
		Method: "GET", Path: api.Prefix + "me/views",
		Summary: "The signed-in person's views: those they have, in the order their menus draw them, each with its screens and whether they hid it, and those they do not have. A route marked x-keystone-view is refused with 403 view_off to a person without that view. The person hides and reorders their own with the views.hidden and views.order settings, and cannot add one.",
		Reply:   Reply{},
		Handle: func(w http.ResponseWriter, r *http.Request, c api.Call) {
			p, err := views.For(r.Context(), o.Install, c.Store)
			if err != nil {
				o.Log.Printf("%s reading the views of tenant %s failed: %v", c.RequestID, c.Store.TenantID(), err)
				api.Error(w, r, http.StatusInternalServerError, "failed", "your views could not be read")
				return
			}
			api.WriteJSON(w, http.StatusOK, ReplyFor(p))
		},
	}}
}
