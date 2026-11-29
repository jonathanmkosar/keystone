package browser

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tools"
)

// Browsing freely (P10-11) against a real browser: a stand-in fare search
// served on this machine, read by the browser's own describe script, so
// what Keystone judges is what the page really is. Every name and place is
// invented. Where no browser is installed the test skips, and browse_test.go
// proves the same with the fake.

type fareSite struct {
	mu    sync.Mutex
	gets  []string
	posts []string
}

func (f *fareSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	if r.Method == http.MethodGet {
		f.gets = append(f.gets, r.URL.Path)
	} else {
		f.posts = append(f.posts, r.Method+" "+r.URL.Path)
	}
	f.mu.Unlock()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	switch r.URL.Path {
	case "/fares":
		fmt.Fprint(w, `<!doctype html><title>Fares</title>
<form method="get" action="/results"><label>Where from? <input name="from"></label> <label>Where to? <input name="to"></label>
<input type="date" name="depart" aria-label="Departing"> <button type="submit">Search</button></form>
<table role="grid"><tr><td><button type="button" aria-label="4 December 2026">4</button></td></tr></table>
<form method="post" action="/book"><input type="hidden" name="fare" value="7"><button>Book</button></form>
<form method="post" action="/contact"><textarea name="msg" aria-label="Message"></textarea><input type="email" name="email" aria-label="Your email"><button>Go</button></form>
<a href="/terms">Terms</a>`)
	case "/results":
		fmt.Fprint(w, `<!doctype html><title>Results</title><p>Two ferries.</p>`)
	default:
		fmt.Fprint(w, `<!doctype html><title>Elsewhere</title>`)
	}
}

func TestARealBrowserBrowsesAFareSearchAndAsksToBook(t *testing.T) {
	program, err := FindProgram("")
	if errors.Is(err, ErrNoBrowser) {
		t.Skip("no Chromium-family browser is installed on this machine; browse_test.go proves browsing with the fake driver")
	}
	if err != nil {
		t.Fatal(err)
	}
	site := &fareSite{}
	srv := httptest.NewServer(site)
	t.Cleanup(srv.Close)
	g := newRig(t, func(o *Options) {
		o.Driver = nil // the real browser
		o.HostAllowed = func(_ context.Context, host string) error {
			if host == "127.0.0.1" {
				return nil
			}
			return errors.New(host + " is not the server of this test")
		}
		o.PageTimeout = 15 * time.Second
		o.PersonName = func(*tenant.Store) string { return "Ada Lantern" }
	})
	t.Logf("driving %s", program)
	if _, err := g.direct(OpenName, `{"url":"`+srv.URL+`/fares"}`); err != nil {
		t.Fatalf("the fare search did not open: %v", err)
	}
	read, err := g.direct(ReadName, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	// The elements as browser_read numbers them: from, to, date, Search, the
	// date in the picker, Book, the message, the email, Go, Terms.
	for _, want := range []string{"[1] text field “Where from?”", "[4] button “Search”", "[5] button “4 December 2026”", "[6] button “Book”", "[8] text field “Your email”", "[9] button “Go”"} {
		if !strings.Contains(read, want) {
			t.Fatalf("the page reads %q, with no %q", read, want)
		}
	}

	browses := map[string][2]string{
		"call_city": {TypeName, `{"element":1,"label":"Where from?","text":"Port Mercy"}`},
		"call_date": {ClickName, `{"element":5,"label":"4 December 2026"}`},
	}
	for id, c := range browses {
		if l := g.look(id, c[0], c[1]); !l.Browses {
			t.Errorf("%s: %+v", id, l)
			continue
		}
		if res := g.call(id, c[0], c[1]); res.Status != tools.StatusOK {
			t.Errorf("%s gave %s: %s", id, res.Status, resultText(res))
		}
	}
	asks := map[string][3]string{
		"call_book":    {ClickName, `{"element":6,"label":"Book"}`, "This books something."},
		"call_email":   {TypeName, `{"element":8,"label":"Your email","text":"ada@example.org"}`, "This types your email address."},
		"call_contact": {ClickName, `{"element":9,"label":"Go"}`, "This sends a form that asks for your email address."},
		"call_name":    {TypeName, `{"element":2,"label":"Where to?","text":"Ada Lantern"}`, "This types your name."},
	}
	for id, c := range asks {
		if l := g.look(id, c[0], c[1]); l.Browses || l.Why != c[2] {
			t.Errorf("%s: %+v, and it must ask with %q", id, l, c[2])
		}
		if res := g.call(id, c[0], c[1]); res.Status != tools.StatusRefused {
			t.Errorf("%s ran with no approval: %s", id, res.Status)
		}
	}
	search := `{"element":4,"label":"Search"}`
	if l := g.look("call_search", ClickName, search); !l.Browses {
		t.Fatalf("the Search button: %+v", l)
	}
	if res := g.call("call_search", ClickName, search); res.Status != tools.StatusOK || !strings.Contains(resultText(res), "“Results”") {
		t.Errorf("the Search button gave %s: %s", res.Status, resultText(res))
	}
	site.mu.Lock()
	defer site.mu.Unlock()
	if len(site.posts) != 0 {
		t.Errorf("the fare site was sent %v", site.posts)
	}
	got := strings.Join(site.gets, " ")
	if !strings.Contains(got, "/results") {
		t.Errorf("the search's results were not asked for: %v", site.gets)
	}
}
