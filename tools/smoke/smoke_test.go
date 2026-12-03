package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// standIn is a server that answers as Keystone does, with switches for the
// ways a broken build answers.
type standIn struct {
	script       string
	noScript     bool
	openSession  bool
	anyPassword  bool
	keepsSession bool
	token        string
}

const testPassword = "invented-stand-in-password"

func (s *standIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	signedIn := false
	if k, err := r.Cookie(cookieName); err == nil && s.token != "" && k.Value == s.token {
		signedIn = true
	}
	answer := func(v any) { json.NewEncoder(w).Encode(v) }
	switch {
	case r.URL.Path == "/":
		w.Write([]byte(`<title>Keystone</title><script type="module" crossorigin src="` + s.script + `"></script>`))
	case r.URL.Path == s.script && !s.noScript:
		w.Write([]byte("console.log(1)"))
	case r.URL.Path == apiPrefix+"signin/people":
		answer(map[string]any{"people": []any{}})
	case r.URL.Path == apiPrefix+"session" && r.Method == "POST":
		var body struct{ Tenant, Password string }
		json.NewDecoder(r.Body).Decode(&body)
		if body.Password != testPassword && !s.anyPassword {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		s.token = "token-of-" + body.Tenant
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: s.token, Secure: true, HttpOnly: true})
		answer(map[string]any{"person": map[string]string{"id": body.Tenant}})
	case r.URL.Path == apiPrefix+"session" && r.Method == "DELETE" && signedIn:
		if !s.keepsSession {
			s.token = ""
		}
		answer(map[string]bool{"signed_out": true})
	case r.URL.Path == apiPrefix+"session" && (signedIn || s.openSession):
		answer(map[string]any{"person": map[string]string{"id": "t-stand-in"}})
	case (r.URL.Path == apiPrefix+"suggestions" || r.URL.Path == apiPrefix+"audit") && signedIn:
		answer(map[string]any{})
	case strings.HasPrefix(r.URL.Path, apiPrefix):
		w.WriteHeader(http.StatusUnauthorized)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// failing runs every step against a stand-in and names the ones that fail.
func failing(t *testing.T, s *standIn, want string) []string {
	t.Helper()
	srv := httptest.NewServer(s)
	defer srv.Close()
	c := newClient(srv.URL)
	who := person{ID: "t-stand-in", Name: "Stand In", Password: testPassword}
	var names []string
	for _, st := range append(noSignInSteps(c, want, time.Second), signedInSteps(c, who)...) {
		if err := st.run(); err != nil {
			names = append(names, st.name)
		}
	}
	return names
}

func TestAWorkingServerPassesEveryStep(t *testing.T) {
	for _, want := range []string{"/assets/index-abc.js", ""} {
		if names := failing(t, &standIn{script: "/assets/index-abc.js"}, want); len(names) != 0 {
			t.Errorf("a working server failed %v, asked for %q", names, want)
		}
	}
}

func TestEachWayABuildIsBrokenFailsItsOwnStep(t *testing.T) {
	cases := []struct {
		name string
		s    *standIn
		want string
	}{
		{"another build's page", &standIn{script: "/assets/index-old.js"}, "the page is this checkout's"},
		{"a page whose script is gone", &standIn{script: "/assets/index-abc.js", noScript: true}, "the page's script is served"},
		{"a session open to anyone", &standIn{script: "/assets/index-abc.js", openSession: true}, "a call with no sign-in is refused"},
		{"any password signs in", &standIn{script: "/assets/index-abc.js", anyPassword: true}, "a wrong password is refused"},
		{"a session that outlives sign-out", &standIn{script: "/assets/index-abc.js", keepsSession: true}, "signing out ends the session"},
	}
	for _, c := range cases {
		names := failing(t, c.s, "/assets/index-abc.js")
		found := false
		for _, n := range names {
			found = found || n == c.want
		}
		if !found {
			t.Errorf("%s failed %v, want %q among them", c.name, names, c.want)
		}
	}
}

func TestAServerThatIsNotThereFailsAfterTheWait(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	base := srv.URL
	srv.Close()
	began := time.Now()
	err := noSignInSteps(newClient(base), "", 600*time.Millisecond)[0].run()
	if err == nil {
		t.Fatal("a server that is not there served the page")
	}
	if took := time.Since(began); took < 500*time.Millisecond || took > 10*time.Second {
		t.Errorf("it gave up after %s, want about the wait", took)
	}
}

func TestOnlyThisMachineIsAsked(t *testing.T) {
	for _, address := range []string{"127.0.0.1:9080", "localhost:9080", "[::1]:9080", "127.8.9.10:80"} {
		if err := onThisMachine(address); err != nil {
			t.Errorf("%s was refused: %v", address, err)
		}
	}
	for _, address := range []string{"example.com:443", "192.0.2.7:9080", "0.0.0.0:9080", "127.0.0.1", "", "[2001:db8::1]:80"} {
		if err := onThisMachine(address); err == nil {
			t.Errorf("%q was taken for this machine", address)
		}
	}
}

func TestTheStartLineAndThePageAreRead(t *testing.T) {
	for line, want := range map[string]string{
		"Keystone is listening on http://127.0.0.1:51234\n": "http://127.0.0.1:51234",
		"Keystone is listening on http://[::1]:80/ \r\n":    "http://[::1]:80",
	} {
		if got, ok := listensAt(line); !ok || got != want {
			t.Errorf("listensAt(%q) = %q, %v, want %q", line, got, ok, want)
		}
	}
	for _, line := range []string{"", "the data folder could not be opened", "http://"} {
		if got, ok := listensAt(line); ok {
			t.Errorf("listensAt(%q) = %q, want none", line, got)
		}
	}
	if got, ok := pageScript(`<script src="/theme.js"></script><script type="module" crossorigin src="/assets/index-DX_sm-ew.js"></script>`); !ok || got != "/assets/index-DX_sm-ew.js" {
		t.Errorf("pageScript read %q, %v", got, ok)
	}
	if got, ok := pageScript(`<script src="https://elsewhere.example/assets/a.js"></script>`); ok {
		t.Errorf("pageScript read %q from a page with no script of its own", got)
	}
}
