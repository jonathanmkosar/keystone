package adminapi

import (
	"errors"
	"net/http"

	"github.com/jonathanmkosar/keystone/internal/adminview"
	"github.com/jonathanmkosar/keystone/internal/api"
)

// The admin's web search providers (P7-08), under /api/v1/admin/web-search:
// general ones for everyone, and ones for one person, kept in data/admin/
// with their keys in the install vault. A key is written and never
// returned. The strategy is the install setting web.strategy, on the install
// settings route; switching a general provider off for one person is their
// tenant-admin setting web.general_off, on the person-settings route.

// SearchOptions are what the routes of the admin's search providers are
// made with.
type SearchOptions struct {
	View *adminview.Search
	Log  *api.Log
}

// AddSearchBody adds one of the admin's providers.
type AddSearchBody struct {
	Name          string  `json:"name"`
	Kind          string  `json:"kind"`
	Endpoint      string  `json:"endpoint,omitempty"`
	MonthlyQuota  int     `json:"monthly_quota,omitempty"`
	FreeQuota     int     `json:"free_quota,omitempty"`
	Resets        string  `json:"resets,omitempty"`
	CostPerSearch float64 `json:"cost_per_search,omitempty"`
	// Trusted marks a SearXNG whose address may be off the home network.
	Trusted bool `json:"trusted,omitempty"`
	// For is everyone (when left out) or one person's id.
	For string `json:"for,omitempty"`
	// Enabled is true when left out.
	Enabled *bool `json:"enabled,omitempty"`
	// Key is the key itself, written to the install vault and never
	// returned.
	Key string `json:"key,omitempty"`
}

// SearchProviderReply answers a route that adds or changes one.
type SearchProviderReply struct {
	Provider adminview.AdminSearchProvider `json:"provider"`
}

// SearchOrderBody orders providers: the names given take the places they
// held, in the order given, and the rest stay where they are.
type SearchOrderBody struct {
	Order []string `json:"order"`
}

// SearchUseReply answers GET /api/v1/admin/web-search/use.
type SearchUseReply struct {
	People []adminview.PersonSearchUse `json:"people"`
}

// SearchRoutes returns the routes of the admin's search providers.
func SearchRoutes(o SearchOptions) []api.Route {
	const (
		all = api.AdminPrefix + "web-search"
		one = all + "/{name}"
	)
	h := searchHandlers{o}
	return []api.Route{
		{Method: "GET", Path: all, Admin: true, Handle: h.list, Reply: adminview.SearchList{},
			Summary: "The admin's web search providers, general and for one person: each entry, whether its key is stored (never the key), its state, what is left of its quota, its next reset or test, its searches and cost this month, and each person's searches of it. A provider for a person who is gone is marked gone."},
		{Method: "POST", Path: all, Admin: true, Handle: h.add, Body: AddSearchBody{}, Reply: SearchProviderReply{},
			Summary: "Add a web search provider for everyone or for one person, last in the order, with its key written to the install vault and never shown again. A name a person's own provider has, or another of the admin's, is 409 exists. A provider for one person is written in their audit log."},
		{Method: "PUT", Path: all, Admin: true, Handle: h.order, Body: SearchOrderBody{}, Reply: adminview.SearchList{},
			Summary: "Order the admin's web search providers: the names given take their places in the order given, and the rest stay where they are."},
		{Method: "GET", Path: all + "/use", Admin: true, Handle: h.use, Reply: SearchUseReply{},
			Summary: "Each person's web search this month: their searches of each of the admin's providers, and their own providers only as counts, never by name or key. Each person's log has the read."},
		{Method: "PUT", Path: one, Admin: true, Handle: h.change, Body: adminview.SearchChange{}, Reply: SearchProviderReply{},
			Summary: "Change one of the admin's web search providers: its address, quota, cost, switch, who it is for, or its key (written, never shown). A change to a provider for one person is written in their audit log."},
		{Method: "DELETE", Path: one, Admin: true, Handle: h.remove, Reply: RemovedReply{},
			Summary: "Remove one of the admin's web search providers, its state and its key. Its counts stay as a record."},
	}
}

type searchHandlers struct{ o SearchOptions }

func (h searchHandlers) fail(w http.ResponseWriter, r *http.Request, c api.Call, what string, err error) {
	switch {
	case errors.Is(err, adminview.ErrNotAdmin):
		api.Error(w, r, http.StatusUnauthorized, "no_session", "sign in first")
	case errors.Is(err, adminview.ErrSearchNotFound):
		api.Error(w, r, http.StatusNotFound, "not_found", "the admin has no search provider of that name")
	case errors.Is(err, adminview.ErrSearchExists):
		api.Error(w, r, http.StatusConflict, "exists", err.Error())
	case errors.Is(err, adminview.ErrSearchBad):
		api.Error(w, r, http.StatusBadRequest, "bad_provider", err.Error())
	default:
		h.o.Log.Printf("%s %s failed: %v", c.RequestID, what, err)
		api.Error(w, r, http.StatusInternalServerError, "failed", what+" failed")
	}
}

func (h searchHandlers) list(w http.ResponseWriter, r *http.Request, c api.Call) {
	if !signedIn(w, r, c) {
		return
	}
	list, err := h.o.View.List(r.Context(), asker(r, c))
	if err != nil {
		h.fail(w, r, c, "listing the admin's search providers", err)
		return
	}
	api.WriteJSON(w, http.StatusOK, list)
}

func (h searchHandlers) add(w http.ResponseWriter, r *http.Request, c api.Call) {
	if !signedIn(w, r, c) {
		return
	}
	var b AddSearchBody
	if !api.ReadJSON(w, r, &b) {
		return
	}
	e := adminview.SearchEntry{Name: b.Name, Kind: b.Kind, Endpoint: b.Endpoint, MonthlyQuota: b.MonthlyQuota, FreeQuota: b.FreeQuota, Resets: b.Resets,
		CostPerSearch: b.CostPerSearch, Trusted: b.Trusted, For: b.For, Enabled: orTrue(b.Enabled)}
	got, err := h.o.View.Add(r.Context(), asker(r, c), e, b.Key)
	if err != nil {
		h.fail(w, r, c, "adding an admin search provider", err)
		return
	}
	api.WriteJSON(w, http.StatusCreated, SearchProviderReply{Provider: got})
}

func (h searchHandlers) order(w http.ResponseWriter, r *http.Request, c api.Call) {
	if !signedIn(w, r, c) {
		return
	}
	var b SearchOrderBody
	if !api.ReadJSON(w, r, &b) {
		return
	}
	list, err := h.o.View.Order(r.Context(), asker(r, c), b.Order)
	if err != nil {
		h.fail(w, r, c, "ordering the admin's search providers", err)
		return
	}
	api.WriteJSON(w, http.StatusOK, list)
}

func (h searchHandlers) use(w http.ResponseWriter, r *http.Request, c api.Call) {
	if !signedIn(w, r, c) {
		return
	}
	people, err := h.o.View.Use(r.Context(), asker(r, c))
	if err != nil {
		h.fail(w, r, c, "reading each person's web search", err)
		return
	}
	api.WriteJSON(w, http.StatusOK, SearchUseReply{People: people})
}

func (h searchHandlers) change(w http.ResponseWriter, r *http.Request, c api.Call) {
	if !signedIn(w, r, c) {
		return
	}
	var ch adminview.SearchChange
	if !api.ReadJSON(w, r, &ch) {
		return
	}
	got, err := h.o.View.Change(r.Context(), asker(r, c), r.PathValue("name"), ch)
	if err != nil {
		h.fail(w, r, c, "changing an admin search provider", err)
		return
	}
	api.WriteJSON(w, http.StatusOK, SearchProviderReply{Provider: got})
}

func (h searchHandlers) remove(w http.ResponseWriter, r *http.Request, c api.Call) {
	if !signedIn(w, r, c) {
		return
	}
	if err := h.o.View.Remove(r.Context(), asker(r, c), r.PathValue("name")); err != nil {
		h.fail(w, r, c, "removing an admin search provider", err)
		return
	}
	api.WriteJSON(w, http.StatusOK, RemovedReply{Removed: true})
}
