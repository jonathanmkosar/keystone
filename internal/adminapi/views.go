package adminapi

import (
	"errors"
	"net/http"

	"keystone/internal/adminview"
	"keystone/internal/api"
	"keystone/internal/views"
)

// Views and view sets (P15-04): the install's named sets of views, and one
// person's views as the admin gave them. Every route reads and changes
// through the view. A person's set, additions and removals are changed
// with PUT /api/v1/admin/people/{id}/settings, as any tenant-admin setting
// is: views.set, views.add and views.remove.

// ViewSetBody is what PUT /api/v1/admin/view-sets takes: a set's name and
// the ids of its views, or remove to take one of the admin's own sets away
// (or put simple back as shipped).
type ViewSetBody struct {
	Name   string   `json:"name"`
	Views  []string `json:"views,omitempty"`
	Remove bool     `json:"remove,omitempty"`
}

// ViewSetsReply answers both view-set routes: the view list and every set,
// and after a change the change as the admin log holds it.
type ViewSetsReply struct {
	Views  []adminview.ViewInfo `json:"views"`
	Sets   []views.Set          `json:"sets"`
	Change *adminview.Change    `json:"change,omitempty"`
}

// ViewRoutes returns the routes for views and view sets. They are admin
// routes, behind the admin door.
func ViewRoutes(o Options) []api.Route {
	h := handlers{o}
	return []api.Route{
		{
			Method: "GET", Path: api.AdminPrefix + "view-sets", Admin: true, Handle: h.viewSets,
			Summary: "The view list and the install's view sets. A view is a part of Keystone a person may or may not have, with its screens, its own routes and its own tools; a set is a named list of views. full is every view and simple is chats, projects, artifacts and general settings. Kept in keystone.json. It reads no person.",
			Reply:   ViewSetsReply{},
		},
		{
			Method: "PUT", Path: api.AdminPrefix + "view-sets", Admin: true, Handle: h.changeViewSet,
			Summary: "Make or change one view set, or with remove take one of the admin's own away or put simple back as shipped. The always-on views are in every set. A name that is not lower-case letters, digits and hyphens, or a view that is not one, is 400 bad_set; full, and removing a shipped set, is 403 fixed_set; removing a set that is not there is 404 not_found. A person still on a removed set has the always-on views and their own additions. The change is in the admin audit log with the set's views before and after.",
			Body:    ViewSetBody{}, Reply: ViewSetsReply{},
		},
		{
			Method: "GET", Path: api.AdminPrefix + "people/{id}/views", Admin: true, Handle: h.personViews,
			Summary: "One person's views as the admin gave them: their set, the views added and taken away, and each view with whether the set gives it and whether they have it. Never their own hiding or order. Changed with PUT /api/v1/admin/people/{id}/settings: views.set, views.add and views.remove. The person's own audit log records the read.",
			Reply:   adminview.PersonViews{},
		},
	}
}

// viewError answers a refused or failed views call. It reports whether
// there was an error.
func (h handlers) viewError(w http.ResponseWriter, r *http.Request, c api.Call, err error, what string) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, views.ErrBadSet):
		api.Error(w, r, http.StatusBadRequest, "bad_set", err.Error())
	case errors.Is(err, views.ErrFixedSet):
		api.Error(w, r, http.StatusForbidden, "fixed_set", err.Error())
	case errors.Is(err, views.ErrNoSet):
		api.Error(w, r, http.StatusNotFound, "not_found", "there is no such view set")
	default:
		return h.settingError(w, r, c, err, what)
	}
	return true
}

func (h handlers) viewSets(w http.ResponseWriter, r *http.Request, c api.Call) {
	if !signedIn(w, r, c) {
		return
	}
	got, err := h.o.View.ViewSets(asker(r, c))
	if h.viewError(w, r, c, err, "reading the view sets") {
		return
	}
	api.WriteJSON(w, http.StatusOK, ViewSetsReply{Views: got.Views, Sets: got.Sets})
}

func (h handlers) changeViewSet(w http.ResponseWriter, r *http.Request, c api.Call) {
	if !signedIn(w, r, c) {
		return
	}
	var body ViewSetBody
	if !api.ReadJSON(w, r, &body) {
		return
	}
	switch {
	case body.Name == "":
		api.Error(w, r, http.StatusBadRequest, "bad_request", "name the view set")
		return
	case body.Remove && len(body.Views) > 0:
		api.Error(w, r, http.StatusBadRequest, "bad_request", "send the set's views or remove, not both")
		return
	}
	var got adminview.ViewSets
	var change adminview.Change
	var err error
	if body.Remove {
		got, change, err = h.o.View.RemoveViewSet(r.Context(), asker(r, c), body.Name)
	} else {
		got, change, err = h.o.View.PutViewSet(r.Context(), asker(r, c), body.Name, body.Views)
	}
	if h.viewError(w, r, c, err, "changing a view set") {
		return
	}
	api.WriteJSON(w, http.StatusOK, ViewSetsReply{Views: got.Views, Sets: got.Sets, Change: &change})
}

func (h handlers) personViews(w http.ResponseWriter, r *http.Request, c api.Call) {
	if !signedIn(w, r, c) {
		return
	}
	got, err := h.o.View.PersonViews(r.Context(), asker(r, c), r.PathValue("id"))
	if h.viewError(w, r, c, err, "reading a person's views") {
		return
	}
	api.WriteJSON(w, http.StatusOK, got)
}
