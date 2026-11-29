package browser

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jonathanmkosar/keystone/internal/tools"
)

// Signing in from the chat against the real browser (P10-10): a stand-in
// site served on this machine as harbour.localhost, with a user name page
// and a password page, and a look-alike of its sign-in on other.localhost.
// The browser takes *.localhost to this machine itself, and over http there
// it is a secure context, as Keystone's rule counts one. Where no browser is
// installed the test skips, saying so, and signinchat_test.go proves the
// same with the fake.

type twoPages struct {
	mu        sync.Mutex
	sessions  map[string]bool
	pending   map[string]bool
	passwords []string // what the password page was sent, in order
	lookalike int      // forms the look-alike was sent
}

func (h *twoPages) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	host := strings.Split(r.Host, ":")[0]
	cookie := func(name string) string {
		if c, err := r.Cookie(name); err == nil {
			return c.Value
		}
		return ""
	}
	fresh := func() string {
		var b [16]byte
		rand.Read(b[:])
		return hex.EncodeToString(b[:])
	}
	userForm := `<!doctype html><title>Sign in to the harbour office</title><form method="post" action="/login" style="margin:40px">
<p><label>Email <input id="u" name="username" autocomplete="username" style="width:300px;height:40px"></label></p>
<p><button id="next" style="width:200px;height:40px">Next</button></p></form>`
	passForm := func(note string) string {
		return `<!doctype html><title>Enter your password</title><p>` + html.EscapeString(note) + `</p><form method="post" action="/password" style="margin:40px">
<p><label>Password <input id="p" type="password" name="password" autocomplete="current-password" style="width:300px;height:40px"></label></p>
<p><button id="go" style="width:200px;height:40px">Sign in</button></p></form>`
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	switch {
	case host == "other.localhost" && r.Method == http.MethodPost:
		h.lookalike++
		fmt.Fprint(w, `<!doctype html><title>Thanks</title>`)
	case host == "other.localhost":
		fmt.Fprint(w, strings.Replace(userForm, `</form>`, `<p><input type="password" name="password" aria-label="Password"></p></form>`, 1))
	case host != "harbour.localhost":
		http.NotFound(w, r)
	case r.URL.Path == "/login" && r.Method == http.MethodPost:
		r.ParseForm()
		if r.PostForm.Get("username") != chatUser {
			fmt.Fprint(w, strings.Replace(userForm, "<form", "<p>We do not know that email.</p><form", 1))
			return
		}
		v := fresh()
		h.pending[v] = true
		http.SetCookie(w, &http.Cookie{Name: "pending", Value: v, Path: "/"})
		http.Redirect(w, r, "/password", http.StatusFound)
	case r.URL.Path == "/login":
		fmt.Fprint(w, userForm)
	case r.URL.Path == "/password" && r.Method == http.MethodPost:
		r.ParseForm()
		h.passwords = append(h.passwords, r.PostForm.Get("password"))
		if !h.pending[cookie("pending")] || r.PostForm.Get("password") != chatPassword {
			fmt.Fprint(w, passForm("That password is not right."))
			return
		}
		v := "realsession" + fresh()
		h.sessions[v] = true
		http.SetCookie(w, &http.Cookie{Name: "harbour_session", Value: v, Path: "/", HttpOnly: true, Expires: time.Now().Add(24 * time.Hour)})
		http.Redirect(w, r, "/berths", http.StatusFound)
	case r.URL.Path == "/password":
		fmt.Fprint(w, passForm("Signing in as "+chatUser))
	case r.URL.Path == "/berths" && h.sessions[cookie("harbour_session")]:
		fmt.Fprint(w, `<!doctype html><title>Your berths</title><p>Berth 7 is yours.</p>`)
	case r.URL.Path == "/berths":
		fmt.Fprint(w, `<!doctype html><title>Signed out</title><p>Sign in to see your berths.</p>`)
	default:
		http.NotFound(w, r)
	}
}

func (h *twoPages) sent() ([]string, int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.passwords...), h.lookalike
}

func TestARealBrowserSignsInFromTheChatThroughTwoPages(t *testing.T) {
	program, err := FindProgram("")
	if errors.Is(err, ErrNoBrowser) {
		t.Skip("no Chromium-family browser is installed on this machine, so the real browser is not driven here; signinchat_test.go proves the rules with the fake driver")
	}
	if err != nil {
		t.Fatal(err)
	}
	h := &twoPages{sessions: map[string]bool{}, pending: map[string]bool{}}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	base := "http://harbour.localhost:" + u.Port()
	g := newRig(t, func(o *Options) {
		o.Driver = nil // the real browser
		o.HostAllowed = func(_ context.Context, host string) error {
			if host == "harbour.localhost" || host == "other.localhost" {
				return nil
			}
			return errors.New(host + " is not the stand-in site")
		}
		o.PageTimeout = 15 * time.Second
	})
	t.Logf("driving %s", program)

	if _, err := g.direct(OpenName, `{"url":"`+base+`/login"}`); err != nil {
		t.Fatalf("the sign-in page did not open: %v", err)
	}
	c := &cards{t: t, s: g.store, can: true, answer: rightCard(true)}
	out, err := g.signInWith(c, "harbour.localhost")
	if err != nil {
		t.Fatalf("the sign-in gave %v", err)
	}
	if !strings.HasPrefix(out, tools.OutsideMark+" Signed in to harbour.localhost as a…@….") || !strings.Contains(out, "“Your berths”") {
		t.Errorf("the result says %q", out)
	}
	if asked := c.cards(); len(asked) != 1 || asked[0].Card != CardSignIn {
		t.Errorf("the cards asked are %+v", asked)
	}
	if got, _ := h.sent(); len(got) != 1 || got[0] != chatPassword {
		t.Errorf("the password page was sent %d forms", len(got))
	}
	heldNowhere(t, g, chatPassword, out)

	// A second sign-in, the browser closed, uses the saved password with no card.
	g.pool.closePerson(g.store.TenantID(), func() error { return nil })
	if _, err := g.direct(OpenName, `{"url":"`+base+`/login"}`); err != nil {
		t.Fatal(err)
	}
	c2 := &cards{t: t, s: g.store, can: true}
	if out, err := g.signInWith(c2, "harbour.localhost"); err != nil || !strings.Contains(out, "“Your berths”") || len(c2.cards()) != 0 {
		t.Errorf("the second sign-in gave %q, %v, with cards %+v", out, err, c2.cards())
	}

	// The look-alike on another host gets nothing, saved password or not.
	if _, err := g.direct(OpenName, `{"url":"http://other.localhost:`+u.Port()+`/login"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := g.signInWith(c2, "harbour.localhost"); err == nil || !strings.Contains(err.Error(), "not on harbour.localhost") {
		t.Errorf("the look-alike gave %v", err)
	}
	if _, n := h.sent(); n != 0 {
		t.Errorf("the look-alike was sent %d forms", n)
	}
}
