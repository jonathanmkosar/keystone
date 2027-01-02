package waymarksweb

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"keystone/internal/api"
	"keystone/internal/knowledge/waymarks/keeper"
	"keystone/internal/secrets"
	"keystone/internal/signin"
	"keystone/internal/tenant"
	"keystone/settings"
)

const ownPage = `<!doctype html><head>
<meta name="waymarks-base" content="" />
<meta name="waymarks-api" content="" />
<meta name="waymarks-home" content="" />
<link rel="icon" href="/favicon.svg" /><script type="module" src="/assets/index-1.js"></script></head>`

// some is an invented set of running instances: a person's id to an address.
type some map[string]string

func (s some) Address(id string) string { return s[id] }
func (s some) Any() string {
	for _, at := range s {
		return at
	}
	return ""
}

// It is offered until someone's address is "off", and Use gives a person the
// address kept under "next", or fails where there is none.
func (s some) Offered() bool { _, off := s["off"]; return !off }
func (s some) Use(_ context.Context, id string) error {
	if s["next"] == "" {
		return errors.New("the folder /invented/place is full")
	}
	s[id] = s["next"]
	return nil
}

// asked is what the invented Waymarks was asked last.
type asked struct {
	method, uri, body string
	header            http.Header
}

type rig struct {
	t        *testing.T
	h        http.Handler
	of       some
	one, two string // sessions
	was      asked
	calls    int
}

// newRig is an install of two people, of whom only the first has a Waymarks.
func newRig(t *testing.T, answer http.HandlerFunc) *rig {
	t.Helper()
	g := &rig{t: t}
	wm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		g.was = asked{r.Method, r.RequestURI, string(b), r.Header.Clone()}
		g.calls++
		answer(w, r)
	}))
	t.Cleanup(wm.Close)
	in, err := tenant.OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	of := some{}
	for i, into := range []*string{&g.one, &g.two} {
		p, err := in.Create([]string{"First Person", "Second Person"}[i])
		if err != nil {
			t.Fatal(err)
		}
		s, err := in.Store(p.ID)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		if i == 0 {
			of[p.ID] = wm.URL
			if err := s.Secrets().Set(keeper.OwnerSecret, "invented-owner-token"); err != nil {
				t.Fatal(err)
			}
		}
		if *into, err = session(s); err != nil {
			t.Fatal(err)
		}
	}
	h, err := api.Handler(api.Options{Install: in, MaxBodyBytes: 1 << 20, Heartbeat: time.Second}, Routes(of))
	if err != nil {
		t.Fatal(err)
	}
	g.h, g.of = h, of
	return g
}

func (g *rig) call(method, target, session, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	if session != "" {
		r.AddCookie(&http.Cookie{Name: api.CookieName, Value: session})
	}
	r.Header.Set("Accept", "application/json")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer made-up-by-the-page")
	w := httptest.NewRecorder()
	g.h.ServeHTTP(w, r)
	return w
}

func jsonAnswer(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Set-Cookie", "waymarks_session=x")
	io.WriteString(w, `{"data":1}`)
}

func TestACallGoesToThePersonsOwnWaymarksWithItsTokenOnly(t *testing.T) {
	g := newRig(t, jsonAnswer)
	w := g.call("POST", "/api/v1/waymarks/v1/spaces/home/pages/a%2Fb?rev=3", g.one, `{"x":1}`)
	if w.Code != 200 || w.Body.String() != `{"data":1}` {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if g.was.method != "POST" || g.was.uri != "/v1/spaces/home/pages/a%2Fb?rev=3" || g.was.body != `{"x":1}` {
		t.Errorf("Waymarks was asked %+v", g.was)
	}
	if got := g.was.header.Get("Authorization"); got != "Bearer invented-owner-token" {
		t.Errorf("the token was %q", got)
	}
	if got := g.was.header.Get("Cookie"); got != "" {
		t.Errorf("Waymarks was sent a cookie")
	}
	if got := w.Header().Get("Set-Cookie"); got != "" {
		t.Errorf("Waymarks set a cookie on Keystone's address: %q", got)
	}
}

func TestNobodyElseReachesIt(t *testing.T) {
	g := newRig(t, jsonAnswer)
	if w := g.call("GET", "/api/v1/waymarks/v1/home", g.two, ""); w.Code != 404 {
		t.Errorf("a person with no Waymarks: %d %s", w.Code, w.Body)
	}
	if w := g.call("GET", "/api/v1/waymarks/v1/home", "", ""); w.Code != 401 {
		t.Errorf("signed out: %d %s", w.Code, w.Body)
	}
	for _, path := range []string{"metrics", "mcp", "v1", "v1/../metrics", "v1%2F..%2Fmetrics", "v1/%2e%2e/metrics"} {
		if w := g.call("GET", "/api/v1/waymarks/"+path, g.one, ""); w.Code == 200 {
			t.Errorf("%s was passed on: %s", path, w.Body)
		}
	}
	if g.calls != 0 {
		t.Errorf("Waymarks was asked %d times: %+v", g.calls, g.was)
	}
}

func TestTheStateSaysWhereItOpens(t *testing.T) {
	g := newRig(t, jsonAnswer)
	for session, want := range map[string]string{g.one: `"/waymarks/"`, g.two: `""`} {
		if w := g.call("GET", "/api/v1/waymarks", session, ""); !strings.Contains(w.Body.String(), `"open":`+want) {
			t.Errorf("%s, not %s", w.Body, want)
		}
	}
}

func TestAPersonAsksForTheirOwn(t *testing.T) {
	g := newRig(t, jsonAnswer)
	ask := func(method, session string) (int, string) {
		w := g.call(method, "/api/v1/waymarks", session, "")
		return w.Code, w.Body.String()
	}
	if code, body := ask("GET", g.two); code != 200 || !strings.Contains(body, `"offered":true`) || !strings.Contains(body, `"using":false`) {
		t.Errorf("before: %d %s", code, body)
	}
	if code, body := ask("POST", g.two); code != 502 || !strings.Contains(body, "not_started") || strings.Contains(body, "/invented/place") {
		t.Errorf("one that did not start: %d %s", code, body)
	}
	g.of["next"] = g.of.Any()
	if code, body := ask("POST", g.two); code != 200 || !strings.Contains(body, `"open":"/waymarks/"`) {
		t.Errorf("asked for: %d %s", code, body)
	}
	if code, _ := ask("POST", ""); code != 401 {
		t.Errorf("signed out: %d", code)
	}
	g.of["off"] = "off"
	if code, body := ask("POST", g.two); code != 409 || !strings.Contains(body, "not_offered") {
		t.Errorf("not offered: %d %s", code, body)
	}
}

// What comes back is served from Keystone's own address, so a file someone
// put in Waymarks must never open there as a page.
func TestAFileIsADownloadWhateverItIs(t *testing.T) {
	g := newRig(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Content-Disposition", "inline")
		w.Header().Set("Content-Security-Policy", "default-src *")
		io.WriteString(w, `<script>steal()</script>`)
	})
	h := g.call("GET", "/api/v1/waymarks/v1/sources/9/file", g.one, "").Header()
	if h.Get("Content-Disposition") != "attachment" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("%v", h)
	}
}

func TestARefusalOfTheTokenOrARedirectIsNotPassedOn(t *testing.T) {
	for _, status := range []int{401, 302} {
		g := newRig(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", "https://other.example/")
			w.WriteHeader(status)
		})
		w := g.call("GET", "/api/v1/waymarks/v1/home", g.one, "")
		if w.Code != 502 || w.Header().Get("Location") != "" || !strings.Contains(w.Body.String(), "waymarks_refused") {
			t.Errorf("%d became %d %v %s", status, w.Code, w.Header(), w.Body)
		}
	}
}

func TestThePagesAreFilledInWithWhereTheyAre(t *testing.T) {
	var last asked
	wm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		last = asked{r.Method, r.RequestURI, "", r.Header.Clone()}
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			io.WriteString(w, "run()")
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, ownPage)
	}))
	defer wm.Close()
	h := Pages(some{"a": wm.URL})
	get := func(target string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", target, nil))
		return w
	}
	for _, target := range []string{"/waymarks", "/waymarks/", "/waymarks/p/12?rev=3", "/waymarks/s/home/notes.v2", "/waymarks/metrics"} {
		w := get(target)
		body := w.Body.String()
		for _, want := range []string{`name="waymarks-base" content="/waymarks"`, `name="waymarks-api" content="/api/v1/waymarks"`, `name="waymarks-home" content="/memory"`,
			`href="/waymarks/favicon.svg"`, `src="/waymarks/assets/index-1.js"`} {
			if w.Code != 200 || !strings.Contains(body, want) {
				t.Errorf("%s: %d, no %s in %s", target, w.Code, want, body)
			}
		}
		if last.uri != "/" || last.header.Get("Authorization") != "" {
			t.Errorf("%s asked %+v", target, last)
		}
		if w.Header().Get("Content-Security-Policy") != policy {
			t.Errorf("%s has no policy", target)
		}
	}
	w := get("/waymarks/assets/index-1.js")
	if w.Body.String() != "run()" || last.uri != "/assets/index-1.js" || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("a file: %+v %v %s", last, w.Header(), w.Body)
	}
}

func TestWithNoneRunningOrAnOldOneItSaysSo(t *testing.T) {
	old := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "<head></head>") }))
	defer old.Close()
	for want, of := range map[string]Instances{"runs no Waymarks": nil, "is not running": some{}, "older than": some{"a": old.URL}} {
		w := httptest.NewRecorder()
		Pages(of).ServeHTTP(w, httptest.NewRequest("GET", "/waymarks/", nil))
		if w.Code < 400 || !strings.Contains(w.Body.String(), want) {
			t.Errorf("%d %s, not %q", w.Code, w.Body, want)
		}
	}
}

func TestTheTokenGoesNowhereButThisComputer(t *testing.T) {
	for _, at := range []string{"", "http://192.0.2.4:80", "http://example.test", "https://127.0.0.1:1", "http://localhost.example:1"} {
		if _, err := loopback(at); err == nil {
			t.Errorf("%q was taken", at)
		}
	}
	if u, err := loopback("http://127.0.0.1:7878"); err != nil || *u != (url.URL{Scheme: "http", Host: "127.0.0.1:7878"}) {
		t.Errorf("%v %v", u, err)
	}
}

// session signs a person in and returns their session's token.
func session(s *tenant.Store) (string, error) {
	reg, err := settings.Registry()
	if err != nil {
		return "", err
	}
	so, err := signin.ReadOptions(func(key string) (string, bool) { s, ok := settings.Lookup(reg, key); return s.Default, ok })
	if err != nil {
		return "", err
	}
	const password = "an invented person's phrase"
	if err := signin.SetPassword(s, password, so); err != nil {
		return "", err
	}
	token, _, err := signin.SignIn(s, password, so)
	return token, err
}
