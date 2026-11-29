package adminapi

import (
	"errors"
	"net/http"

	"github.com/jonathanmkosar/keystone/internal/adminview"
	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/sharedconnectors"
	"github.com/jonathanmkosar/keystone/internal/sharedservice"
)

// The admin's connectors (P7-10), under /api/v1/admin/default-connectors:
// the connectors the admin gives everyone or one person, kept in
// data/admin/ with their tokens in the install vault. The path has no part
// named connectors, a word the admin isolation check keeps for a person's
// own connector routes, which no admin route may have. A token is written
// and never returned. A connector that runs a command is added from the
// command line only (go run ./tools/admin connector add). Switching a
// general connector off for one person is their tenant-admin setting
// connectors.general_off, on the person-settings route.

// ConnectorOptions are what the routes of the admin's connectors are made
// with.
type ConnectorOptions struct {
	View *adminview.Connectors
	Log  *api.Log
}

// ConnectorsReply answers GET /api/v1/admin/default-connectors.
type ConnectorsReply struct {
	Connectors []adminview.AdminConnector `json:"connectors"`
}

// AddConnectorBody adds a remote connector for everyone or one person.
type AddConnectorBody struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	URL   string `json:"url"`
	Local bool   `json:"local"`
	// For is everyone (when left out) or one person's id.
	For    string               `json:"for"`
	Limits sharedservice.Limits `json:"limits"`
	// Enabled and Outside are true when left out.
	Enabled *bool `json:"enabled,omitempty"`
	Outside *bool `json:"outside,omitempty"`
	// Token is stored in the install vault and never returned.
	Token string `json:"token,omitempty"`
	// A command, its arguments, environment or token variable are refused
	// with 403 command_line_only.
	Transport string            `json:"transport,omitempty"`
	Command   string            `json:"command,omitempty"`
	Args      []string          `json:"args,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	TokenEnv  string            `json:"token_env,omitempty"`
	// Check reaches it after it is stored and lists its tools. True when
	// left out.
	Check *bool `json:"check,omitempty"`
}

// ConnectorReply answers a route that adds, changes or checks one.
type ConnectorReply struct {
	Connector adminview.AdminConnector `json:"connector"`
}

// ConnectorRoutes returns the routes of the admin's connectors.
func ConnectorRoutes(o ConnectorOptions) []api.Route {
	const (
		all = api.AdminPrefix + "default-connectors"
		one = all + "/{name}"
	)
	h := connectorHandlers{o}
	return []api.Route{
		{Method: "GET", Path: all, Admin: true, Handle: h.list, Reply: ConnectorsReply{},
			Summary: "The admin's connectors, for everyone and for one person: each entry, whether its token is stored (never the token), the tools it listed, its state, its calls this minute, hour, day and month for the whole install against its limits less the reserve, and each person's calls this month."},
		{Method: "POST", Path: all, Admin: true, Handle: h.add, Body: AddConnectorBody{}, Reply: ConnectorReply{},
			Summary: "Add a remote connector for everyone or for one person, with its token written to the install vault and never shown again, and reach it to list its tools. A connector that runs a command is 403 command_line_only: it is added with go run ./tools/admin connector add. A name a person's own connector has, or another of the admin's, is 409 exists. A connector for one person is written in their audit log."},
		{Method: "PUT", Path: one, Admin: true, Handle: h.change, Body: adminview.ConnectorChange{}, Reply: ConnectorReply{},
			Summary: "Change one of the admin's connectors: its label, address, who it is for, limits, switches, or its token (written, never shown). A command connector's address and command stay as the command line set them. A change to a connector for one person is written in their audit log."},
		{Method: "DELETE", Path: one, Admin: true, Handle: h.remove, Reply: RemovedReply{},
			Summary: "Remove one of the admin's connectors, its token and its counts."},
		{Method: "POST", Path: one + "/check", Admin: true, Handle: h.check, Reply: ConnectorReply{},
			Summary: "Reach one of the admin's connectors now and keep the tools it lists, or why it could not be reached. The check costs no call and moves its state as a soft test does."},
	}
}

type connectorHandlers struct{ o ConnectorOptions }

func (h connectorHandlers) fail(w http.ResponseWriter, r *http.Request, c api.Call, what string, err error) {
	switch {
	case errors.Is(err, adminview.ErrNotAdmin):
		api.Error(w, r, http.StatusUnauthorized, "no_session", "sign in first")
	case errors.Is(err, adminview.ErrCommandLineOnly):
		api.Error(w, r, http.StatusForbidden, "command_line_only", err.Error())
	case errors.Is(err, sharedconnectors.ErrNotFound):
		api.Error(w, r, http.StatusNotFound, "not_found", "the admin has no connector of that name")
	case errors.Is(err, sharedconnectors.ErrExists):
		api.Error(w, r, http.StatusConflict, "exists", err.Error())
	case errors.Is(err, sharedconnectors.ErrBad):
		api.Error(w, r, http.StatusBadRequest, "bad_connector", err.Error())
	default:
		h.o.Log.Printf("%s %s failed: %v", c.RequestID, what, err)
		api.Error(w, r, http.StatusInternalServerError, "failed", what+" failed")
	}
}

func (h connectorHandlers) list(w http.ResponseWriter, r *http.Request, c api.Call) {
	if !signedIn(w, r, c) {
		return
	}
	list, err := h.o.View.List(r.Context(), asker(r, c))
	if err != nil {
		h.fail(w, r, c, "listing the admin's connectors", err)
		return
	}
	api.WriteJSON(w, http.StatusOK, ConnectorsReply{Connectors: list})
}

func orTrue(b *bool) bool { return b == nil || *b }

func (h connectorHandlers) add(w http.ResponseWriter, r *http.Request, c api.Call) {
	if !signedIn(w, r, c) {
		return
	}
	var b AddConnectorBody
	if !api.ReadJSON(w, r, &b) {
		return
	}
	if b.Name == "" {
		api.Error(w, r, http.StatusBadRequest, "bad_connector", "name the connector")
		return
	}
	e := sharedconnectors.Entry{Name: b.Name, Label: b.Label, Transport: b.Transport, URL: b.URL, Local: b.Local, For: b.For,
		Limits: b.Limits, Enabled: orTrue(b.Enabled), Outside: orTrue(b.Outside), Command: b.Command, Args: b.Args, Env: b.Env, TokenEnv: b.TokenEnv}
	got, err := h.o.View.Add(r.Context(), asker(r, c), e, b.Token)
	if err != nil {
		h.fail(w, r, c, "adding an admin connector", err)
		return
	}
	if orTrue(b.Check) && got.Enabled {
		if checked, err := h.o.View.Check(r.Context(), asker(r, c), got.Name); err == nil {
			got = checked
		}
	}
	api.WriteJSON(w, http.StatusCreated, ConnectorReply{Connector: got})
}

func (h connectorHandlers) change(w http.ResponseWriter, r *http.Request, c api.Call) {
	if !signedIn(w, r, c) {
		return
	}
	var ch adminview.ConnectorChange
	if !api.ReadJSON(w, r, &ch) {
		return
	}
	got, err := h.o.View.Update(r.Context(), asker(r, c), r.PathValue("name"), ch)
	if err != nil {
		h.fail(w, r, c, "changing an admin connector", err)
		return
	}
	api.WriteJSON(w, http.StatusOK, ConnectorReply{Connector: got})
}

func (h connectorHandlers) remove(w http.ResponseWriter, r *http.Request, c api.Call) {
	if !signedIn(w, r, c) {
		return
	}
	if err := h.o.View.Remove(r.Context(), asker(r, c), r.PathValue("name")); err != nil {
		h.fail(w, r, c, "removing an admin connector", err)
		return
	}
	api.WriteJSON(w, http.StatusOK, RemovedReply{Removed: true})
}

func (h connectorHandlers) check(w http.ResponseWriter, r *http.Request, c api.Call) {
	if !signedIn(w, r, c) {
		return
	}
	got, err := h.o.View.Check(r.Context(), asker(r, c), r.PathValue("name"))
	if err != nil {
		h.fail(w, r, c, "checking an admin connector", err)
		return
	}
	api.WriteJSON(w, http.StatusOK, ConnectorReply{Connector: got})
}
