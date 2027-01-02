// Package waymarksweb opens each person's own Waymarks inside Keystone
// (P12-06, decision 1118). Keystone runs that Waymarks on 127.0.0.1
// (internal/knowledge/waymarks/keeper), where only this computer reaches it,
// so its pages and its calls pass through here.
//
// The pages are at /waymarks/. They are the same built files for everyone
// and hold nothing of anyone's, so they need no session, as Keystone's own
// page needs none. Their calls are routes of the API like any other: signed
// in, recorded before they run, and given to the one instance that is the
// signed-in person's, with its owner's token out of their vault. The browser
// never has that token, and Waymarks never has the browser's cookie.
//
// Both are served from Keystone's own address, so what a Waymarks answers
// is held to: a call answers with data, a stream or a download, never with
// a page a browser would run. docs/architecture/knowledge-waymarks.md.
package waymarksweb

import (
	"context"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"
	"time"

	"keystone/internal/api"
	"keystone/internal/knowledge"
	"keystone/internal/knowledge/waymarks"
	"keystone/internal/knowledge/waymarks/keeper"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/settings"
)

const (
	// Base is where the pages are.
	Base = "/waymarks"
	// home is where Leave Waymarks goes: the page the way in is on.
	home = "/memory"
	// calls is where the pages' calls go.
	calls = api.Prefix + "waymarks"
	// pageMax is the most Waymarks' one page may hold. It is under 2 KB.
	pageMax = 1 << 20
	// pageWait is how long an instance on this computer has to give a file.
	pageWait = 10 * time.Second
)

// policy is Waymarks' own policy for its page: nothing from another site,
// and no other page around it.
const policy = "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; " +
	"font-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"

// Instances are the Waymarks Keystone runs. *keeper.Keeper is one.
type Instances interface {
	// Address is where one person's instance is, or "" when none runs.
	Address(tenantID string) string
	// Any is where any instance is, or "" when none runs.
	Any() string
	// Offered says whether a person here may choose one.
	Offered() bool
	// Use gives a person theirs now, and makes it their knowledge store.
	Use(ctx context.Context, tenantID string) error
}

// State answers GET waymarks, and POST waymarks.
type State struct {
	// Offered says the admin offers a Waymarks of their own to each person.
	Offered bool `json:"offered"`
	// Using says the person's knowledge store is Waymarks: the one Keystone
	// runs for them, or one at an address of their own.
	Using bool `json:"using"`
	// Open is where the person's own Waymarks opens inside Keystone, or ""
	// when Keystone runs none for them.
	Open string `json:"open"`
}

type server struct {
	of      Instances
	through http.RoundTripper
}

func newServer(of Instances) *server {
	return &server{of: of, through: &http.Transport{
		// An instance is on this computer, whatever proxy the network has.
		Proxy:              nil,
		DisableCompression: true,
		MaxIdleConns:       32,
		IdleConnTimeout:    time.Minute,
	}}
}

// Routes returns the routes a person's own Waymarks is reached by. of is nil
// when Keystone runs none for anyone.
func Routes(of Instances) []api.Route {
	s := newServer(of)
	out := []api.Route{{
		Method: "GET", Path: calls, Handle: s.state,
		Summary: "Whether a Waymarks of their own is offered to the person, whether they use Waymarks, and where the one Keystone runs for them opens, or nothing when it runs none.",
		Reply:   State{},
	}, {
		Method: "POST", Path: calls, Handle: s.use,
		Summary: "Gives the signed-in person a Waymarks of their own, run by Keystone, and makes it their knowledge store. It answers when it runs, which may take some seconds. The store they had keeps what it holds. To stop, choose another knowledge store: nothing in their Waymarks is deleted. 409 when the admin does not offer it.",
		Reply:   State{},
	}}
	for _, method := range []string{"GET", "POST", "PUT", "DELETE"} {
		out = append(out, api.Route{
			Method: method, Path: calls + "/{path...}", Handle: s.call,
			Summary: "A call of Waymarks' own pages, passed to the Waymarks Keystone runs for the signed-in person and to no other. The path after waymarks/ is one of Waymarks' own, which start with v1/. It answers as Waymarks answers. The person's owner token is added here and is never sent back.",
		})
	}
	return out
}

func (s *server) state(w http.ResponseWriter, r *http.Request, c api.Call) {
	store, err := storeOf(r.Context(), c.Store)
	if err != nil {
		api.Error(w, r, http.StatusInternalServerError, "internal", "Your knowledge store could not be read.")
		return
	}
	out := State{Using: store == waymarks.Name}
	if s.of != nil {
		out.Offered = s.of.Offered()
		if s.of.Address(c.Store.TenantID()) != "" {
			out.Open = Base + "/"
		}
	}
	api.WriteJSON(w, http.StatusOK, out)
}

// storeOf is the name of the person's knowledge store.
func storeOf(ctx context.Context, s *tenant.Store) (string, error) {
	reg, err := settings.Registry()
	if err != nil {
		return "", err
	}
	return tenantsettings.Get(ctx, s, reg, knowledge.SettingAdapter)
}

// use gives the person their Waymarks.
func (s *server) use(w http.ResponseWriter, r *http.Request, c api.Call) {
	if s.of == nil || !s.of.Offered() {
		api.Error(w, r, http.StatusConflict, "not_offered", "Waymarks is not turned on here. An admin turns it on.")
		return
	}
	if err := s.of.Use(r.Context(), c.Store.TenantID()); err != nil {
		// What failed is in the server's log, and may name folders there.
		api.Error(w, r, http.StatusBadGateway, "not_started", "Your Waymarks could not be started, and your memory is as it was. The reason is in the server's log.")
		return
	}
	s.state(w, r, c)
}

// call passes one call on to the signed-in person's instance.
func (s *server) call(w http.ResponseWriter, r *http.Request, c api.Call) {
	asked := r.PathValue("path")
	if !strings.HasPrefix(asked, "v1/") || path.Clean(asked) != strings.TrimSuffix(asked, "/") {
		api.Error(w, r, http.StatusNotFound, "no_route", "Waymarks has no such call.")
		return
	}
	at := ""
	if s.of != nil {
		at = s.of.Address(c.Store.TenantID())
	}
	to, err := loopback(at)
	if err != nil {
		api.Error(w, r, http.StatusNotFound, "not_running", "Keystone is not running a Waymarks for you.")
		return
	}
	token, _, err := c.Store.Secrets().Get(keeper.OwnerSecret)
	if err != nil || token == "" {
		api.Error(w, r, http.StatusBadGateway, "no_token", "The token of your Waymarks is not in your vault.")
		return
	}
	pass := httputil.ReverseProxy{
		Transport: s.through,
		ErrorLog:  log.New(io.Discard, "", 0), // api.Handler's log has the call and its status
		Rewrite: func(p *httputil.ProxyRequest) {
			to.Path, _ = url.PathUnescape(strings.TrimPrefix(p.In.URL.EscapedPath(), calls))
			to.RawPath = strings.TrimPrefix(p.In.URL.EscapedPath(), calls)
			to.RawQuery = p.In.URL.RawQuery
			p.Out.URL, p.Out.Host = to, to.Host
			// Only what a call needs. Above all not the session's cookie.
			p.Out.Header = http.Header{"Authorization": {"Bearer " + token}, "User-Agent": {"Keystone"}}
			for _, name := range []string{"Accept", "Content-Type", "Last-Event-Id"} {
				if v := p.In.Header.Get(name); v != "" {
					p.Out.Header.Set(name, v)
				}
			}
		},
		ModifyResponse: hold,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if r.Context().Err() != nil {
				return // the page went away
			}
			if refused, ok := err.(refusal); ok {
				api.Error(w, r, http.StatusBadGateway, "waymarks_refused", string(refused))
				return
			}
			api.Error(w, r, http.StatusBadGateway, "not_running", "Your Waymarks did not answer. Keystone starts it again by itself.")
		},
	}
	pass.ServeHTTP(w, r)
}

// refusal is an answer of Waymarks that is not passed on.
type refusal string

func (r refusal) Error() string { return string(r) }

// hold keeps an answer of Waymarks to what may come from Keystone's own
// address: of its headers the few that say what it is, and nothing a
// browser would open as a page. It answers calls with JSON, an event stream
// or a download, and a download is made one whatever it says of itself.
func hold(resp *http.Response) error {
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		// The person is signed in to Keystone. A 401 would send them to sign in.
		return refusal("Your Waymarks no longer knows the token Keystone keeps for it.")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return refusal("Your Waymarks answered with an address to go to, which Keystone does not follow.")
	}
	had := resp.Header
	h := http.Header{}
	for _, name := range []string{"Content-Type", "Content-Length", "Content-Disposition", "Retry-After"} {
		if v := had.Get(name); v != "" {
			h.Set(name, v)
		}
	}
	kind, _, _ := mime.ParseMediaType(had.Get("Content-Type"))
	if resp.StatusCode != http.StatusNoContent && kind != "application/json" && kind != "text/event-stream" {
		if d, _, err := mime.ParseMediaType(had.Get("Content-Disposition")); err != nil || d != "attachment" {
			h.Set("Content-Disposition", "attachment")
		}
	}
	h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; sandbox")
	resp.Header = h
	return nil
}

// loopback reads an instance's address. The token goes there, so an address
// that is not this computer is none.
func loopback(address string) (*url.URL, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	if ip := net.ParseIP(u.Hostname()); u.Scheme != "http" || ip == nil || !ip.IsLoopback() {
		return nil, fmt.Errorf("%q is not an address of this computer", address)
	}
	return u, nil
}

// Pages serves Waymarks' pages under Base. Any instance has the same files,
// so any that runs is asked, with no token: they hold nothing of anyone's.
func Pages(of Instances) http.Handler {
	s := newServer(of)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if of == nil {
			say(w, http.StatusNotFound, "Keystone runs no Waymarks here. An admin turns it on.")
			return
		}
		to, err := loopback(of.Any())
		if err != nil {
			say(w, http.StatusServiceUnavailable, "Waymarks is not running. Keystone starts it again by itself: try again in a minute.")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), pageWait)
		defer cancel()
		// A file is under assets, or beside the page with an extension.
		// Everything else is a place in Waymarks, which is the page itself.
		name := strings.TrimPrefix(path.Clean("/"+strings.TrimPrefix(r.URL.Path, Base)), "/")
		file := strings.HasPrefix(name, "assets/") || !strings.Contains(name, "/") && path.Ext(name) != ""
		if !file {
			name = ""
		}
		to.Path = "/" + name
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, to.String(), nil)
		if err != nil {
			say(w, http.StatusNotFound, "Waymarks has no such file.")
			return
		}
		resp, err := s.through.RoundTrip(req)
		if err != nil {
			say(w, http.StatusBadGateway, "Waymarks did not answer. Try again in a minute.")
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			say(w, http.StatusNotFound, "Waymarks has no such file.")
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", policy)
		h.Set("Content-Type", resp.Header.Get("Content-Type"))
		if file {
			h.Set("Cache-Control", "no-cache")
			if strings.HasPrefix(name, "assets/") {
				h.Set("Cache-Control", "public, max-age=31536000, immutable") // its content's hash is in its name
			}
			if r.Method == http.MethodGet {
				_, _ = io.Copy(w, resp.Body)
			}
			return
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, pageMax))
		if err != nil {
			say(w, http.StatusBadGateway, "Waymarks did not answer. Try again in a minute.")
			return
		}
		page, ok := placed(string(raw))
		if !ok {
			say(w, http.StatusBadGateway, "This Waymarks is older than Keystone can open. Release Keystone with a newer one: --waymarks and its folder.")
			return
		}
		h.Set("Cache-Control", "no-cache")
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, page)
		}
	})
}

// placed is Waymarks' page with where it is filled in: the three empty tags
// it has for this (its decision 0007), and Base before the files it names.
// It is false for a page without them, which would only work at the root.
func placed(page string) (string, bool) {
	for name, at := range map[string]string{"base": Base, "api": calls, "home": home} {
		empty := `<meta name="waymarks-` + name + `" content=""`
		if !strings.Contains(page, empty) {
			return "", false
		}
		page = strings.Replace(page, empty, strings.TrimSuffix(empty, `"`)+at+`"`, 1)
	}
	for _, attr := range []string{`src="/`, `href="/`} {
		page = strings.ReplaceAll(page, attr, strings.TrimSuffix(attr, "/")+Base+"/")
	}
	return page, true
}

// say answers with one line of plain text.
func say(w http.ResponseWriter, status int, line string) {
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, line, status)
}
