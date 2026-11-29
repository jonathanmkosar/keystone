package web

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// A person's web search routes (P7-08), under /api/v1/web-search: their own
// providers, which they add, change, key, order and remove, and the admin's
// they get, by name only. A person manages only what they added: a name of
// the admin's is not found on their routes. No reply holds a key or a key's
// name, only whether a key is stored; a key is sent once, in the body that
// stores it, and goes to the person's own vault.

// RouteOptions are what a person's web search routes are made with.
type RouteOptions struct {
	// Install is the data folder, whose data/admin/ holds the admin's
	// providers. Nil means a person's own alone.
	Install *tenant.Install
	Log     *api.Log
	// Now stands for the clock, for tests. Nil means time.Now.
	Now func() time.Time
}

// Row is one of a person's own providers as their screens show it. It
// holds no key and no key name: only whether a key is stored.
type Row struct {
	Name          string  `json:"name"`
	Kind          string  `json:"kind"`
	KindTitle     string  `json:"kind_title"`
	Endpoint      string  `json:"endpoint,omitempty"`
	MonthlyQuota  int     `json:"monthly_quota"`
	FreeQuota     int     `json:"free_quota"`
	Resets        string  `json:"resets,omitempty"`
	CostPerSearch float64 `json:"cost_per_search"`
	Enabled       bool    `json:"enabled"`
	TakesKey      bool    `json:"takes_key"`
	KeySet        bool    `json:"key_set"`
	// State is ready, cooling, out, failing or refused, with Why; Until is
	// when cooling ends or a known reset, and TestDue when the next soft
	// test may run.
	State   StateName `json:"state"`
	Why     string    `json:"why,omitempty"`
	Until   time.Time `json:"until,omitzero"`
	TestDue time.Time `json:"test_due,omitzero"`
	// Left is what is left of the quota, when known, and LeftFrom where
	// that comes from: provider or count.
	Left     *int   `json:"left,omitempty"`
	LeftFrom string `json:"left_from,omitempty"`
	// Searches and CostMicros are this calendar month's, in UTC.
	Searches   int   `json:"searches"`
	CostMicros int64 `json:"cost_micros"`
}

// RowOf is a provider's view as a person's screens show it.
func RowOf(v View) Row {
	return Row{Name: v.Name, Kind: v.Kind, KindTitle: KindTitle(v.Kind), Endpoint: v.Endpoint, MonthlyQuota: v.MonthlyQuota, FreeQuota: v.FreeQuota,
		Resets: v.Resets, CostPerSearch: v.CostPerSearch, Enabled: v.Enabled, TakesKey: v.Key != "", KeySet: v.KeySet,
		State: v.State, Why: v.Why, Until: v.Until, TestDue: v.TestDue, Left: v.Left, LeftFrom: v.LeftFrom, Searches: v.Searches, CostMicros: v.CostMicros}
}

// SearchReply answers GET /api/v1/web-search.
type SearchReply struct {
	// Own are the person's own providers, in the order a search tries them.
	Own []Row `json:"own"`
	// Offered are the admin's providers the person gets, by name only, in
	// the order a search tries them after their own.
	Offered []Offer `json:"offered"`
	// OfferedProblem says why the admin's could not be read, when they
	// could not.
	OfferedProblem string `json:"offered_problem,omitempty"`
	// Kinds are the kinds of provider a person may add.
	Kinds []KindRow `json:"kinds"`
}

// AddBody adds one of a person's own providers.
type AddBody struct {
	Name          string  `json:"name"`
	Kind          string  `json:"kind"`
	Endpoint      string  `json:"endpoint,omitempty"`
	MonthlyQuota  int     `json:"monthly_quota,omitempty"`
	FreeQuota     int     `json:"free_quota,omitempty"`
	Resets        string  `json:"resets,omitempty"`
	CostPerSearch float64 `json:"cost_per_search,omitempty"`
	// Enabled is true when left out.
	Enabled *bool `json:"enabled,omitempty"`
	// Key is the key itself, written to the person's own vault as
	// search.<name> and never returned.
	Key string `json:"key,omitempty"`
}

// ChangeBody changes one of a person's own providers. A field left out
// stays as it is.
type ChangeBody struct {
	Endpoint      *string  `json:"endpoint,omitempty"`
	MonthlyQuota  *int     `json:"monthly_quota,omitempty"`
	FreeQuota     *int     `json:"free_quota,omitempty"`
	Resets        *string  `json:"resets,omitempty"`
	CostPerSearch *float64 `json:"cost_per_search,omitempty"`
	Enabled       *bool    `json:"enabled,omitempty"`
	// Key, when given, is stored in place of the one there, and never
	// returned. A refused provider comes back with a new key by itself.
	Key *string `json:"key,omitempty"`
}

// OrderBody orders providers: the names given take the places they held,
// in the order given, and the rest stay where they are.
type OrderBody struct {
	Order []string `json:"order"`
}

// ProviderReply answers a route that adds or changes one provider.
type ProviderReply struct {
	Provider Row `json:"provider"`
}

// RemovedReply answers a route that removes one provider.
type RemovedReply struct {
	Removed bool `json:"removed"`
}

// Routes returns a person's web search routes.
func Routes(o RouteOptions) []api.Route {
	const (
		all       = api.Prefix + "web-search"
		providers = all + "/providers"
		one       = providers + "/{name}"
	)
	h := routes{o}
	return []api.Route{
		{Method: "GET", Path: all, Handle: h.list, Reply: SearchReply{},
			Summary: "Your web search providers, in the order a search tries them, each with its state, what is left of its quota, its next reset or test and its searches this month, and whether its key is stored (never the key); then the admin's providers you get, by name and state only; and the kinds you may add."},
		{Method: "POST", Path: providers, Handle: h.add, Body: AddBody{}, Reply: ProviderReply{},
			Summary: "Add a web search provider of your own, last in your order, with its key written to your vault and never shown again. A name taken by another provider is 409 exists; an entry that does not pass its checks is 400 bad_provider."},
		{Method: "PUT", Path: providers, Handle: h.order, Body: OrderBody{}, Reply: SearchReply{},
			Summary: "Order your own web search providers: the names given take their places in the order given."},
		{Method: "PUT", Path: one, Handle: h.change, Body: ChangeBody{}, Reply: ProviderReply{},
			Summary: "Change one of your own web search providers: its address, quota, reset day, cost, switch, or its key (written, never shown). One of the admin's is 404: you change only what you added."},
		{Method: "DELETE", Path: one, Handle: h.remove, Reply: RemovedReply{},
			Summary: "Remove one of your own web search providers, its state and its key. Its counts stay as a record. One of the admin's is 404."},
	}
}

type routes struct{ o RouteOptions }

func (h routes) now() time.Time {
	if h.o.Now != nil {
		return h.o.Now()
	}
	return time.Now()
}

// providers are the person's own, after the move of provider.tavily, as a
// search makes it, so the screen and the next search agree; and the
// admin's, which may be nil.
func (h routes) providers(ctx context.Context, s *tenant.Store) (*Providers, *Install, error) {
	var inst *Install
	if h.o.Install != nil {
		var err error
		if inst, err = OpenInstall(h.o.Install); err != nil {
			return nil, nil, err
		}
	}
	if err := moveTavily(ctx, s, h.now()); err != nil {
		return nil, nil, err
	}
	ps := Own(s, inst)
	ps.now = h.now
	return ps, inst, nil
}

// fail answers an error: a refusal in its own words, anything else as a
// failure, logged.
func (h routes) fail(w http.ResponseWriter, r *http.Request, c api.Call, what string, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		api.Error(w, r, http.StatusNotFound, "not_found", "you have no search provider of that name")
	case errors.Is(err, ErrExists):
		api.Error(w, r, http.StatusConflict, "exists", err.Error())
	case errors.Is(err, ErrBad):
		api.Error(w, r, http.StatusBadRequest, "bad_provider", err.Error())
	default:
		if h.o.Log != nil {
			h.o.Log.Printf("%s %s failed: %v", c.RequestID, what, err)
		}
		api.Error(w, r, http.StatusInternalServerError, "failed", what+" failed")
	}
}

func (h routes) reply(ctx context.Context, s *tenant.Store, ps *Providers, inst *Install) (SearchReply, error) {
	views, err := ps.List(ctx)
	if err != nil {
		return SearchReply{}, err
	}
	out := SearchReply{Own: []Row{}, Offered: []Offer{}, Kinds: KindRows()}
	for _, v := range views {
		out.Own = append(out.Own, RowOf(v))
	}
	offers, err := Offered(ctx, s, inst)
	if err != nil {
		out.OfferedProblem = err.Error()
	} else if offers != nil {
		out.Offered = offers
	}
	return out, nil
}

func (h routes) list(w http.ResponseWriter, r *http.Request, c api.Call) {
	ps, inst, err := h.providers(r.Context(), c.Store)
	if err != nil {
		h.fail(w, r, c, "reading your search providers", err)
		return
	}
	out, err := h.reply(r.Context(), c.Store, ps, inst)
	if err != nil {
		h.fail(w, r, c, "reading your search providers", err)
		return
	}
	api.WriteJSON(w, http.StatusOK, out)
}

func (h routes) one(w http.ResponseWriter, r *http.Request, c api.Call, ps *Providers, name string, status int) {
	v, err := ps.Get(r.Context(), name)
	if err != nil {
		h.fail(w, r, c, "reading a search provider", err)
		return
	}
	api.WriteJSON(w, status, ProviderReply{Provider: RowOf(v)})
}

func (h routes) add(w http.ResponseWriter, r *http.Request, c api.Call) {
	var b AddBody
	if !api.ReadJSON(w, r, &b) {
		return
	}
	ps, _, err := h.providers(r.Context(), c.Store)
	if err != nil {
		h.fail(w, r, c, "adding a search provider", err)
		return
	}
	p := Provider{Name: b.Name, Kind: b.Kind, Endpoint: b.Endpoint, MonthlyQuota: b.MonthlyQuota, FreeQuota: b.FreeQuota, Resets: b.Resets,
		CostPerSearch: b.CostPerSearch, Enabled: b.Enabled == nil || *b.Enabled}
	if err := ps.AddEntry(r.Context(), p, b.Key); err != nil {
		h.fail(w, r, c, "adding a search provider", err)
		return
	}
	h.one(w, r, c, ps, p.Name, http.StatusCreated)
}

func (h routes) change(w http.ResponseWriter, r *http.Request, c api.Call) {
	var b ChangeBody
	if !api.ReadJSON(w, r, &b) {
		return
	}
	ps, _, err := h.providers(r.Context(), c.Store)
	if err != nil {
		h.fail(w, r, c, "changing a search provider", err)
		return
	}
	name := r.PathValue("name")
	ch := Change{Endpoint: b.Endpoint, MonthlyQuota: b.MonthlyQuota, FreeQuota: b.FreeQuota, Resets: b.Resets, CostPerSearch: b.CostPerSearch,
		Enabled: b.Enabled, Key: b.Key}
	if err := ps.ChangeEntry(r.Context(), name, ch); err != nil {
		h.fail(w, r, c, "changing a search provider", err)
		return
	}
	h.one(w, r, c, ps, name, http.StatusOK)
}

func (h routes) remove(w http.ResponseWriter, r *http.Request, c api.Call) {
	ps, _, err := h.providers(r.Context(), c.Store)
	if err != nil {
		h.fail(w, r, c, "removing a search provider", err)
		return
	}
	if err := ps.RemoveEntry(r.Context(), r.PathValue("name")); err != nil {
		h.fail(w, r, c, "removing a search provider", err)
		return
	}
	api.WriteJSON(w, http.StatusOK, RemovedReply{Removed: true})
}

func (h routes) order(w http.ResponseWriter, r *http.Request, c api.Call) {
	var b OrderBody
	if !api.ReadJSON(w, r, &b) {
		return
	}
	ps, inst, err := h.providers(r.Context(), c.Store)
	if err != nil {
		h.fail(w, r, c, "ordering your search providers", err)
		return
	}
	if err := ps.OrderEntries(r.Context(), b.Order); err != nil {
		h.fail(w, r, c, "ordering your search providers", err)
		return
	}
	out, err := h.reply(r.Context(), c.Store, ps, inst)
	if err != nil {
		h.fail(w, r, c, "reading your search providers", err)
		return
	}
	api.WriteJSON(w, http.StatusOK, out)
}
