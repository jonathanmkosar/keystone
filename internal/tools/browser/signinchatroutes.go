package browser

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jonathanmkosar/keystone/internal/api"
)

// The routes of a site's saved password (P10-10), in Signed-in sites: Change
// password, Remove password, and Sign in by itself or Ask first. Each is a
// person's own, through the call's store, and none gives a password back.
// The API's log line and audit entry hold the method, the path and the
// status, never a body; saving and removing write one audit entry each,
// naming the site alone.

// PasswordBody saves a site's user name and password.
type PasswordBody struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// SignInHowBody sets how the agent's browser signs in to a site with its
// saved password.
type SignInHowBody struct {
	// SignIn is self (sign in by itself) or ask (ask first).
	SignIn string `json:"signin"`
}

func passwordRoutes() []api.Route {
	return []api.Route{
		{Method: "PUT", Path: api.Prefix + "browser/sites/{site}/password", Handle: putPassword, Body: PasswordBody{}, Reply: Site{},
			Summary: "Change password (P10-10): saves the person's user name and password for one of their sites in their vault, sealed, replacing any saved before. Keystone types them only on that site's own pages, over https; no route gives them back."},
		{Method: "DELETE", Path: api.Prefix + "browser/sites/{site}/password", Handle: deletePassword, Reply: Site{},
			Summary: "Remove password (P10-10): deletes the saved user name and password of one of the person's sites from their vault. The site's kept sign-in stays until the site ends it, or Forget."},
		{Method: "PUT", Path: api.Prefix + "browser/sites/{site}/signin", Handle: putSignInHow, Body: SignInHowBody{}, Reply: Site{},
			Summary: "Sign in by itself (self) or Ask first (ask), for one of the person's sites (P10-10): whether the agent's browser signs in with the saved password without asking, or asks the person first each time."},
	}
}

func putPassword(w http.ResponseWriter, r *http.Request, c api.Call) {
	id, ok := siteParam(w, r)
	if !ok {
		return
	}
	var b PasswordBody
	if !api.ReadJSON(w, r, &b) {
		return
	}
	x, err := siteByID(r.Context(), c.Store, id)
	if err != nil {
		siteAnswer(w, r, x, err)
		return
	}
	if err := checkSignIn(strings.TrimSpace(b.Username), b.Password); err != nil {
		api.Error(w, r, http.StatusBadRequest, "invalid", err.Error())
		return
	}
	x, err = SavePassword(r.Context(), c.Store, x.Domain, b.Username, b.Password)
	siteAnswer(w, r, x, err)
}

func deletePassword(w http.ResponseWriter, r *http.Request, c api.Call) {
	id, ok := siteParam(w, r)
	if !ok {
		return
	}
	x, err := RemovePassword(r.Context(), c.Store, id)
	siteAnswer(w, r, x, err)
}

func putSignInHow(w http.ResponseWriter, r *http.Request, c api.Call) {
	id, ok := siteParam(w, r)
	if !ok {
		return
	}
	var b SignInHowBody
	if !api.ReadJSON(w, r, &b) {
		return
	}
	if b.SignIn != SignInSelf && b.SignIn != SignInAsk {
		api.Error(w, r, http.StatusBadRequest, "invalid", `signin is "self" (sign in by itself) or "ask" (ask first)`)
		return
	}
	x, err := SetSignIn(r.Context(), c.Store, id, b.SignIn)
	if errors.Is(err, ErrNoSite) {
		api.Error(w, r, http.StatusNotFound, "not_found", err.Error())
		return
	}
	siteAnswer(w, r, x, err)
}
