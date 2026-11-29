package browser

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"

	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// The routes of signed-in sites and the sign-in view (P10-09). Each is a
// person's own: it reads and writes the signed-in person's database and
// folder through the call's store and nothing else, and none is an admin's,
// so the shell refuses an admin token on every one. The view's routes reach
// the browser through the pool the server's tools were made with.

var siteIDShape = regexp.MustCompile(`^[0-9a-f]{32}$`)

// SitesReply is the person's signed-in sites.
type SitesReply struct {
	Sites []Site `json:"sites"`
	// BrowserUse says the person has browser use on; a site can be listed
	// only then.
	BrowserUse bool `json:"browser_use"`
	// Signing names the site of the sign-in view, while one is open.
	Signing string `json:"signing,omitempty"`
}

// SiteBody lists a site.
type SiteBody struct {
	Domain string `json:"domain"`
}

// SensitiveBody switches a site's sensitive mark.
type SensitiveBody struct {
	Sensitive *bool `json:"sensitive"`
}

// SignInBody opens the sign-in view for a site.
type SignInBody struct {
	Site string `json:"site"`
}

// FrameBody is one poll of the sign-in view: the person's clicks, scrolls
// and keys since the last.
type FrameBody struct {
	Events []InputEvent `json:"events"`
}

func signInRoutes() []api.Route {
	return []api.Route{
		{Method: "GET", Path: api.Prefix + "browser/sites", Handle: listSites, Reply: SitesReply{},
			Summary: "The person's signed-in sites (P10-09): each with when it was added, last signed in and last used, and whether it is sensitive."},
		{Method: "POST", Path: api.Prefix + "browser/sites", Handle: addSite, Body: SiteBody{}, Reply: Site{},
			Summary: "Lists a site, by its main domain, for the agent's browser to keep a sign-in for (P10-09). Refused while browser use is off."},
		{Method: "PATCH", Path: api.Prefix + "browser/sites/{site}", Handle: patchSite, Body: SensitiveBody{}, Reply: Site{},
			Summary: "Marks a signed-in site sensitive, or not (P10-09): a chat that reads a sensitive site goes only to local or trusted models."},
		{Method: "DELETE", Path: api.Prefix + "browser/sites/{site}", Handle: forgetSite, Reply: Site{},
			Summary: "Forgets a signed-in site (P10-09): its kept sign-in and its row go, and the person's browser is closed. The site's own sign-out is the person's to do."},
		{Method: "POST", Path: api.Prefix + "browser/signin", Handle: openSignIn, Body: SignInBody{}, Reply: Site{},
			Summary: "Opens the sign-in view for one of the person's sites (P10-09): the agent's browser, started for them alone with their kept sign-ins, at the site's front page. A person's page, never a tool."},
		{Method: "POST", Path: api.Prefix + "browser/signin/frame", Handle: signInFrame, Body: FrameBody{}, Reply: Frame{},
			Summary: "One poll of the sign-in view (P10-09): the person's clicks, scrolls and keys since the last go to the page, and a screenshot comes back. What they type is written nowhere."},
		{Method: "GET", Path: api.Prefix + "browser/signin/shots/{shot}", Handle: signInShot,
			Summary: "The sign-in view's last screenshot (P10-09), as a JPEG, by the number its poll gave. Kept in memory only, and only while the view is open."},
		{Method: "POST", Path: api.Prefix + "browser/signin/done", Handle: signInDone, Reply: Closed{},
			Summary: "Done in the sign-in view (P10-09): the listed sites' cookies are kept, sealed in the person's folder, and the browser is closed."},
		{Method: "POST", Path: api.Prefix + "browser/signin/cancel", Handle: signInCancel, Reply: Closed{},
			Summary: "Cancel in the sign-in view (P10-09): the browser is closed and nothing of the session is kept."},
	}
}

func notRunning(w http.ResponseWriter, r *http.Request) {
	api.Error(w, r, http.StatusServiceUnavailable, "not_running", "browser use is not running on this server")
}

func browserOn(r *http.Request, s *tenant.Store) bool {
	if p := live.Load(); p != nil {
		return p.o.Enabled(r.Context(), s)
	}
	return enabledInSettings(r.Context(), s)
}

func listSites(w http.ResponseWriter, r *http.Request, c api.Call) {
	sites, err := Sites(r.Context(), c.Store)
	if err != nil {
		api.Error(w, r, http.StatusInternalServerError, "failed", "the signed-in sites could not be read")
		return
	}
	if sites == nil {
		sites = []Site{}
	}
	reply := SitesReply{Sites: sites, BrowserUse: browserOn(r, c.Store)}
	if p := live.Load(); p != nil {
		p.flush(r.Context(), c.Store)
		if x, open := p.ViewOpen(c.Store.TenantID()); open {
			reply.Signing = x.Domain
		}
	}
	api.WriteJSON(w, http.StatusOK, reply)
}

func addSite(w http.ResponseWriter, r *http.Request, c api.Call) {
	var b SiteBody
	if !api.ReadJSON(w, r, &b) {
		return
	}
	if !browserOn(r, c.Store) {
		api.Error(w, r, http.StatusConflict, "browser_off", "a site can be listed only while browser use is on")
		return
	}
	x, err := AddSite(r.Context(), c.Store, b.Domain)
	if err != nil {
		api.Error(w, r, http.StatusBadRequest, "invalid", err.Error())
		return
	}
	api.WriteJSON(w, http.StatusOK, x)
}

func siteParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.PathValue("site")
	if !siteIDShape.MatchString(id) {
		api.Error(w, r, http.StatusNotFound, "not_found", ErrNoSite.Error())
		return "", false
	}
	return id, true
}

func patchSite(w http.ResponseWriter, r *http.Request, c api.Call) {
	id, ok := siteParam(w, r)
	if !ok {
		return
	}
	var b SensitiveBody
	if !api.ReadJSON(w, r, &b) {
		return
	}
	if b.Sensitive == nil {
		api.Error(w, r, http.StatusBadRequest, "invalid", "say whether the site is sensitive")
		return
	}
	x, err := SetSensitive(r.Context(), c.Store, id, *b.Sensitive)
	siteAnswer(w, r, x, err)
}

func forgetSite(w http.ResponseWriter, r *http.Request, c api.Call) {
	id, ok := siteParam(w, r)
	if !ok {
		return
	}
	var x Site
	forget := func() (err error) {
		x, err = ForgetSite(r.Context(), c.Store, id)
		return err
	}
	var err error
	if p := live.Load(); p != nil {
		err = p.closePerson(c.Store.TenantID(), forget)
		p.flush(r.Context(), c.Store)
	} else {
		err = forget()
	}
	siteAnswer(w, r, x, err)
}

func siteAnswer(w http.ResponseWriter, r *http.Request, x Site, err error) {
	switch {
	case errors.Is(err, ErrNoSite):
		api.Error(w, r, http.StatusNotFound, "not_found", err.Error())
	case err != nil:
		api.Error(w, r, http.StatusInternalServerError, "failed", err.Error())
	default:
		api.WriteJSON(w, http.StatusOK, x)
	}
}

func openSignIn(w http.ResponseWriter, r *http.Request, c api.Call) {
	var b SignInBody
	if !api.ReadJSON(w, r, &b) {
		return
	}
	p := live.Load()
	if p == nil {
		notRunning(w, r)
		return
	}
	if !siteIDShape.MatchString(b.Site) {
		api.Error(w, r, http.StatusNotFound, "not_found", ErrNoSite.Error())
		return
	}
	x, err := p.OpenSignIn(r.Context(), c.Store, b.Site)
	switch {
	case errors.Is(err, ErrNoSite):
		api.Error(w, r, http.StatusNotFound, "not_found", err.Error())
	case err != nil && err.Error() == Off:
		api.Error(w, r, http.StatusConflict, "browser_off", err.Error())
	case err != nil:
		api.Error(w, r, http.StatusConflict, "not_opened", err.Error())
	default:
		api.WriteJSON(w, http.StatusOK, x)
	}
}

func signInFrame(w http.ResponseWriter, r *http.Request, c api.Call) {
	var b FrameBody
	if !api.ReadJSON(w, r, &b) {
		return
	}
	p := live.Load()
	if p == nil {
		notRunning(w, r)
		return
	}
	f, err := p.SignInFrame(r.Context(), c.Store, b.Events)
	clear(b.Events)
	if err != nil {
		api.Error(w, r, http.StatusBadRequest, "invalid", err.Error())
		return
	}
	api.WriteJSON(w, http.StatusOK, f)
}

func signInShot(w http.ResponseWriter, r *http.Request, c api.Call) {
	p := live.Load()
	n, err := strconv.Atoi(r.PathValue("shot"))
	if p == nil || err != nil || n < 1 {
		api.Error(w, r, http.StatusNotFound, "not_found", "there is no such screenshot of the sign-in view")
		return
	}
	data, ok := p.SignInShot(c.Store.TenantID(), n)
	if !ok {
		api.Error(w, r, http.StatusNotFound, "not_found", "there is no such screenshot of the sign-in view")
		return
	}
	head := w.Header()
	head.Set("Content-Type", "image/jpeg")
	head.Set("Content-Length", strconv.Itoa(len(data)))
	head.Set("Cache-Control", "no-store")
	head.Set("X-Content-Type-Options", "nosniff")
	head.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

func signInDone(w http.ResponseWriter, r *http.Request, c api.Call)   { closeSignIn(w, r, c, true) }
func signInCancel(w http.ResponseWriter, r *http.Request, c api.Call) { closeSignIn(w, r, c, false) }

func closeSignIn(w http.ResponseWriter, r *http.Request, c api.Call, keep bool) {
	p := live.Load()
	if p == nil {
		notRunning(w, r)
		return
	}
	got, err := p.CloseSignIn(r.Context(), c.Store, keep)
	switch {
	case errors.Is(err, ErrNoView):
		api.Error(w, r, http.StatusConflict, "no_view", err.Error())
	case err != nil:
		api.Error(w, r, http.StatusInternalServerError, "failed", "the sign-in could not be kept: "+err.Error())
	default:
		api.WriteJSON(w, http.StatusOK, got)
	}
}
