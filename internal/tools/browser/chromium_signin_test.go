package browser

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jonathanmkosar/keystone/internal/audit"
	"github.com/jonathanmkosar/keystone/internal/tools"
)

// Signed-in sites against the real browser (P10-09): a stand-in site served
// on this machine, reached by the names harbour.localhost and
// other.localhost, which the browser takes to this machine itself. Its
// sign-in form takes an invented password, sets a session cookie and sends
// the browser through the second site, which sets a cookie of its own, to
// the page behind the sign-in. Where no browser is installed the test
// skips, saying so, and signin_test.go proves the same with the fake.

// standIn is the stand-in site. It counts what was sent to it.
type standIn struct {
	mu       sync.Mutex
	sessions map[string]bool
	roster   int
	port     string
}

func (h *standIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	host := strings.Split(r.Host, ":")[0]
	signedIn := false
	if c, err := r.Cookie(standInSession); err == nil {
		h.mu.Lock()
		signedIn = h.sessions[c.Value]
		h.mu.Unlock()
	}
	switch {
	case host == "other.localhost" && r.URL.Path == "/hop":
		http.SetCookie(w, &http.Cookie{Name: "hop", Value: otherSiteValue, Path: "/"})
		next := r.URL.Query().Get("next")
		if u, err := url.Parse(next); err != nil || u.Hostname() != "harbour.localhost" {
			http.Error(w, "no", http.StatusBadRequest)
			return
		}
		http.Redirect(w, r, next, http.StatusFound)
	case host != "harbour.localhost":
		http.NotFound(w, r)
	case r.URL.Path == "/" && !signedIn:
		fmt.Fprint(w, `<!doctype html><title>Sign in to the harbour office</title>
<form method="post" action="/session" style="margin:40px">
<p><input id="u" name="user" aria-label="User name" style="width:300px;height:40px"></p>
<p><input id="p" type="password" name="password" aria-label="Password" style="width:300px;height:40px"></p>
<p><button id="go" style="width:200px;height:40px">Sign in</button></p></form>`)
	case r.URL.Path == "/":
		http.Redirect(w, r, "/berths", http.StatusFound)
	case r.URL.Path == "/session" && r.Method == http.MethodPost:
		r.ParseForm()
		if r.PostForm.Get("password") != standInPassword || r.PostForm.Get("user") != "ada" {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		var b [16]byte
		rand.Read(b[:])
		v := "realsession" + hex.EncodeToString(b[:])
		h.mu.Lock()
		h.sessions[v] = true
		h.mu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: standInSession, Value: v, Path: "/", HttpOnly: true, Expires: time.Now().Add(24 * time.Hour)})
		http.Redirect(w, r, "http://other.localhost:"+h.port+"/hop?next="+url.QueryEscape("http://harbour.localhost:"+h.port+"/berths"), http.StatusFound)
	case r.URL.Path == "/berths" && signedIn:
		fmt.Fprint(w, `<!doctype html><title>Your berths</title><p>Signed in as Ada Lantern. Berth 7 is yours.</p>
<form method="post" action="/roster"><button>Add</button></form>`)
	case r.URL.Path == "/berths":
		fmt.Fprint(w, `<!doctype html><title>Signed out</title><p>Sign in to see your berths.</p>`)
	case r.URL.Path == "/roster" && r.Method == http.MethodPost && signedIn:
		h.mu.Lock()
		h.roster++
		h.mu.Unlock()
		fmt.Fprint(w, `<!doctype html><title>Added</title><p>Berth 8 is added.</p>`)
	default:
		http.NotFound(w, r)
	}
}

func (h *standIn) rostered() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.roster
}

// rectOf is the centre of an element of the real browser's page.
func rectOf(t *testing.T, b Browser, id string) (float64, float64) {
	t.Helper()
	c, ok := b.(*chromium)
	if !ok {
		t.Fatal("not the real browser")
	}
	var at struct{ X, Y float64 }
	if err := c.eval(context.Background(), `JSON.stringify((() => { const r = document.getElementById('`+id+`').getBoundingClientRect(); return {X: r.left + r.width/2, Y: r.top + r.height/2}; })())`, &at); err != nil {
		t.Fatalf("the element %s could not be found: %v", id, err)
	}
	return at.X, at.Y
}

func TestARealBrowserSignsInToAStandInSite(t *testing.T) {
	program, err := FindProgram("")
	if errors.Is(err, ErrNoBrowser) {
		t.Skip("no Chromium-family browser is installed on this machine, so the real browser is not driven here; signin_test.go proves the rules with the fake driver")
	}
	if err != nil {
		t.Fatal(err)
	}
	h := &standIn{sessions: map[string]bool{}}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	h.port = u.Port()
	base := "http://harbour.localhost:" + h.port
	g := newRig(t, func(o *Options) {
		o.Driver = nil // the real browser
		o.HostAllowed = func(_ context.Context, host string) error {
			if host == "harbour.localhost" || host == "other.localhost" {
				return nil
			}
			return errors.New(host + " is not the stand-in site")
		}
		o.SiteAddress = func(string) string { return base + "/" }
		o.PageTimeout = 15 * time.Second
	})
	t.Logf("driving %s", program)

	x, err := AddSite(context.Background(), g.store, "harbour.localhost")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.pool.OpenSignIn(reqCtx(), g.store, x.ID); err != nil {
		t.Fatalf("the sign-in view did not open: %v", err)
	}
	sess := g.pool.existing(g.store.TenantID())
	ux, uy := rectOf(t, sess.b, "u")
	px, py := rectOf(t, sess.b, "p")
	events := []InputEvent{{Type: "click", X: ux, Y: uy}, {Type: "key", Key: "a", Code: "KeyA"}, {Type: "key", Key: "d", Code: "KeyD"}, {Type: "key", Key: "a", Code: "KeyA"}, {Type: "click", X: px, Y: py}}
	events = append(events, keys(standInPassword)...)
	if _, err := g.pool.SignInFrame(reqCtx(), g.store, events); err != nil {
		t.Fatal(err)
	}
	var f Frame
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if f, err = g.pool.SignInFrame(reqCtx(), g.store, nil); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(f.URL, "/berths") {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !strings.HasSuffix(f.URL, "/berths") || f.Title != "Your berths" || f.Image == "" {
		t.Fatalf("the person's keys did not sign in: the view shows %q at %s", f.Title, f.URL)
	}
	all, _ := sess.b.AllCookies(context.Background())
	value, other := "", false
	for _, c := range all {
		switch c.Name {
		case standInSession:
			value = c.Value
		case "hop":
			other = c.Domain == "other.localhost"
		}
	}
	if value == "" || !other {
		t.Fatalf("after the sign-in the browser holds %d cookies, the session %v and the other site's %v", len(all), value != "", other)
	}
	closed, err := g.pool.CloseSignIn(reqCtx(), g.store, true)
	if err != nil || len(closed.Kept["harbour.localhost"]) != 1 || len(closed.Kept) != 1 {
		t.Fatalf("Done kept %+v, %v", closed, err)
	}

	// Only the listed site's cookie is kept, sealed: no value, and not the
	// password, in plain text anywhere in the person's folder or the audit log.
	kept, err := keptCookies(g.store, x)
	if err != nil || len(kept) != 1 || kept[0].Value != value {
		t.Fatalf("the kept cookies are %d, %v", len(kept), err)
	}
	for _, secret := range []string{value, standInPassword, otherSiteValue} {
		if found := folderHolds(t, g.store, []byte(secret)); len(found) > 0 {
			t.Errorf("a secret is in plain text in %v", found)
		}
	}
	entries, _ := audit.List(context.Background(), g.store, audit.Filter{})
	for _, e := range entries {
		if s := e.Action + e.Sent + e.Received; strings.Contains(s, standInPassword) || strings.Contains(s, value) {
			t.Errorf("an audit entry holds the password or the session: %s", e.Action)
		}
	}

	// A new browser for a turn opens the page behind the sign-in signed in.
	out, err := g.direct(OpenName, `{"url":"`+base+`/berths"}`)
	if err != nil || !strings.Contains(out, "“Your berths”") || !strings.HasPrefix(out, tools.OutsideMark+" Signed in to harbour.localhost as you.") {
		t.Fatalf("the page behind the sign-in gave %q, %v", out, err)
	}
	if _, err := g.direct(ReadName, `{}`); err != nil {
		t.Fatal(err)
	}
	// A click there not decided as one on the signed-in site is not made;
	// decided and approved, it is made once.
	if _, err := g.direct(ClickName, `{"element":1,"label":"Add"}`); err == nil || h.rostered() != 0 {
		t.Errorf("an undecided click gave %v, and the site had %d", err, h.rostered())
	}
	if site := SiteForCall(context.Background(), g.reg, g.store, g.chat, "call_"+ClickName, ClickName); site != "harbour.localhost" {
		t.Fatalf("SiteForCall gave %q", site)
	}
	if out, err := g.direct(ClickName, `{"element":1,"label":"Add"}`); err != nil || !strings.Contains(out, "“Added”") || h.rostered() != 1 {
		t.Errorf("the approved click gave %q, %v, and the site had %d", out, err, h.rostered())
	}

	// Forget: the file goes, and the page is signed out.
	if err := g.pool.closePerson(g.store.TenantID(), func() error { _, err := ForgetSite(context.Background(), g.store, x.ID); return err }); err != nil {
		t.Fatal(err)
	}
	if _, err := g.store.FilesFolder().ReadFile(keptName(x.ID)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the sealed file is still there: %v", err)
	}
	out, err = g.direct(OpenName, `{"url":"`+base+`/berths"}`)
	if err != nil || !strings.Contains(out, "“Signed out”") {
		t.Errorf("after Forget the page gave %q, %v", out, err)
	}
}
