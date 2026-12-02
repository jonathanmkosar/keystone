package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jonathanmkosar/keystone/internal/access"
	"github.com/jonathanmkosar/keystone/internal/access/accesstest"
	"github.com/jonathanmkosar/keystone/internal/audit"
	"github.com/jonathanmkosar/keystone/internal/signin"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// Invented addresses, used in a temporary folder only.
const (
	emailOne     = "test.person.one@example.test"
	emailTwo     = "test.person.two@example.test"
	emailNobody  = "nobody.here@example.test"
	accessDoor   = Prefix + "session/access"
	emailHeader  = "Cf-Access-Authenticated-User-Email"
	accessAction = "POST /api/v1/session/access"
)

// accessFixture is the shell with sign-in through Access on, checked
// against a stand-in team, and two people who each have an email.
type accessFixture struct {
	*fixture
	team *accesstest.Team
}

func newAccessFixture(t *testing.T, on bool) *accessFixture {
	t.Helper()
	in, err := tenant.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &accessFixture{fixture: &fixture{t: t, in: in, log: &safeBuffer{}}}
	o := testOptions()
	for i, p := range []struct{ name, password, email string }{
		{"Test Person One", passwordOne, emailOne}, {"Test Person Two", passwordTwo, emailTwo},
	} {
		made, err := in.Create(p.name)
		if err != nil {
			t.Fatal(err)
		}
		s, err := in.Store(made.ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := signin.SetPassword(s, p.password, o); err != nil {
			t.Fatal(err)
		}
		s.Close()
		if err := in.SetEmail(made.ID, p.email); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			f.one = made.ID
		} else {
			f.two = made.ID
		}
	}
	if f.team, err = accesstest.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.team.Close)
	var verifier *access.Verifier
	if on {
		if verifier, err = f.team.Verifier(f.team.Options()); err != nil {
			t.Fatal(err)
		}
	}
	log := NewLog(f.log)
	f.routes = ShellRoutes(Shell{Install: in, SignIn: o, ListPeople: true, PageLimit: 50, Version: "test",
		Routes: func() []Route { return f.routes }, Log: log, Access: verifier})
	if f.h, err = Handler(Options{Install: in, Log: log, MaxBodyBytes: 1024, Heartbeat: 10 * time.Millisecond}, f.routes); err != nil {
		t.Fatal(err)
	}
	return f
}

// knock calls the Access door with the given headers and returns the
// reply, the session token from the cookie, and the recorder.
func (f *accessFixture) knock(header ...string) (AccessReply, string, *httptest.ResponseRecorder) {
	f.t.Helper()
	rec := f.do("POST", accessDoor, "", "", header...)
	var reply AccessReply
	json.Unmarshal(rec.Body.Bytes(), &reply)
	token := ""
	for _, c := range rec.Result().Cookies() {
		if c.Name == CookieName {
			token = c.Value
		}
	}
	return reply, token, rec
}

// sessions counts the sessions a person has.
func (f *accessFixture) sessions(id string) int {
	f.t.Helper()
	s, err := f.in.Store(id)
	if err != nil {
		f.t.Fatal(err)
	}
	defer s.Close()
	var n int
	if err := s.DB().QueryRow("SELECT COUNT(*) FROM signin_sessions").Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func TestAValidAccessTokenSignsItsPersonInWithNoCard(t *testing.T) {
	f := newAccessFixture(t, true)
	claims := f.team.Claims(emailOne)
	ends := time.Now().Add(20 * time.Minute).Truncate(time.Second)
	claims["exp"] = ends.Unix()
	proof := f.team.Token(claims)

	reply, token, rec := f.knock(access.Header, proof)
	if rec.Code != http.StatusOK || reply.State != AccessSignedIn {
		t.Fatalf("status %d, state %q: %s", rec.Code, reply.State, rec.Body)
	}
	if reply.Person == nil || reply.Person.ID != f.one || reply.Person.Name != "Test Person One" {
		t.Errorf("signed in as %+v, want person one", reply.Person)
	}
	if reply.Session == nil || reply.Session.Method != signin.MethodAccess {
		t.Errorf("the session is %+v, want its method to be %s", reply.Session, signin.MethodAccess)
	}
	if id, _ := signin.TenantOf(token); id != f.one {
		t.Fatalf("the session cookie names tenant %q, want person one", id)
	}
	// The session is an ordinary one: it opens the person's own routes.
	var me SessionReply
	if rec := f.do("GET", Prefix+"session", token, ""); rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &me) != nil || me.Person.ID != f.one {
		t.Errorf("the session did not open person one's routes: %d %s", rec.Code, rec.Body)
	}
	// It ends with the token that bought it, not an hour later (the
	// fixture's signin.session_lifetime).
	if !reply.Session.Expires.Equal(ends.UTC()) {
		t.Errorf("the session ends at %s, want the token's end, %s", reply.Session.Expires, ends.UTC())
	}

	// The sign-in is in person one's audit log under its own action, and
	// nothing is in person two's.
	var mine []audit.Entry
	for _, e := range f.entries(f.one) {
		if e.Action == accessAction {
			mine = append(mine, e)
		}
		if e.Action == signInAction {
			t.Errorf("the sign-in was written as a password sign-in: %+v", e)
		}
	}
	if len(mine) != 1 || mine[0].Outcome != audit.OutcomeOK || mine[0].Status != http.StatusOK || mine[0].Kind != audit.KindAPI {
		t.Errorf("person one's log holds %+v, want one ok entry for %s", mine, accessAction)
	}
	if n := len(f.entries(f.two)); n != 0 {
		t.Errorf("person two's log holds %d entries after person one signed in", n)
	}
	// The token is in no log.
	raw, _ := json.Marshal(f.entries(f.one))
	if strings.Contains(string(raw), proof) || strings.Contains(f.log.String(), proof) || strings.Contains(rec.Body.String(), proof) {
		t.Error("the Access token is in a log or in the reply")
	}

	// The cookie carries the token as well as the header does, and each
	// person's token opens that person and no other.
	r := httptest.NewRequest("POST", accessDoor, nil)
	r.AddCookie(&http.Cookie{Name: access.Cookie, Value: f.team.TokenFor(emailTwo)})
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	var two AccessReply
	if json.Unmarshal(w.Body.Bytes(), &two) != nil || two.State != AccessSignedIn || two.Person.ID != f.two {
		t.Errorf("person two's token in the cookie: %d %s", w.Code, w.Body)
	}
}

func TestAnAccessTokenThatDoesNotVerifyOpensNothing(t *testing.T) {
	f := newAccessFixture(t, true)
	with := func(key string, value any) map[string]any {
		c := f.team.Claims(emailOne)
		c[key] = value
		return c
	}
	forged, err := f.team.Forged(f.team.Claims(emailOne))
	if err != nil {
		t.Fatal(err)
	}
	for name, proof := range map[string]string{
		"a bad signature":  forged,
		"a wrong audience": f.team.Token(with("aud", []string{"another-application's-tag"})),
		"a wrong issuer":   f.team.Token(with("iss", "https://another-team.example.test")),
		"an expired token": f.team.Token(with("exp", time.Now().Add(-time.Hour).Unix())),
		"no signature":     f.team.Unsigned(f.team.Claims(emailOne)),
	} {
		// The plain email header says person one, and counts for nothing.
		reply, token, rec := f.knock(access.Header, proof, emailHeader, emailOne)
		var body ErrorBody
		json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != http.StatusUnauthorized || body.Code != "access_refused" || token != "" || reply.State != "" {
			t.Errorf("%s: status %d, code %q, state %q, cookie %v", name, rec.Code, body.Code, reply.State, token != "")
		}
		if strings.Contains(rec.Body.String(), "signature") || strings.Contains(rec.Body.String(), "audience") || strings.Contains(rec.Body.String(), "expired") {
			t.Errorf("%s: the door said why: %s", name, rec.Body)
		}
	}
	if a, b := f.sessions(f.one), f.sessions(f.two); a != 0 || b != 0 {
		t.Errorf("refused tokens left %d and %d sessions", a, b)
	}
	if a, b := len(f.entries(f.one)), len(f.entries(f.two)); a != 0 || b != 0 {
		t.Errorf("refused tokens wrote %d and %d audit entries", a, b)
	}
	// The reason is in the server's log, for whoever runs the install.
	for _, why := range []string{"signature does not match", "another application", "another team", "expired"} {
		if !strings.Contains(f.log.String(), why) {
			t.Errorf("the server's log does not say %q", why)
		}
	}
}

func TestThePlainEmailHeaderAloneSignsNobodyIn(t *testing.T) {
	f := newAccessFixture(t, true)
	reply, token, rec := f.knock(emailHeader, emailOne)
	if rec.Code != http.StatusOK || reply.State != AccessNone || token != "" || reply.Person != nil {
		t.Errorf("status %d, state %q, cookie %v: %s", rec.Code, reply.State, token != "", rec.Body)
	}
	if f.sessions(f.one) != 0 {
		t.Error("the plain email header opened a session")
	}
}

func TestAVerifiedEmailThatIsNobodysGetsNoAccountAndNoSession(t *testing.T) {
	f := newAccessFixture(t, true)
	reply, token, rec := f.knock(access.Header, f.team.TokenFor(emailNobody))
	if rec.Code != http.StatusOK || reply.State != AccessNoAccount {
		t.Fatalf("status %d, state %q: %s", rec.Code, reply.State, rec.Body)
	}
	if token != "" || reply.Person != nil || reply.Session != nil {
		t.Errorf("an email that is nobody's got a session: %s", rec.Body)
	}
	if reply.Email != emailNobody || reply.SignOut != "/cdn-cgi/access/logout" {
		t.Errorf("the reply names %q and the sign-out path %q", reply.Email, reply.SignOut)
	}
	if a, b := f.sessions(f.one), f.sessions(f.two); a != 0 || b != 0 {
		t.Errorf("an email that is nobody's left %d and %d sessions", a, b)
	}
	// The server's log keeps the address cut short, not whole.
	if log := f.log.String(); strings.Contains(log, emailNobody) || !strings.Contains(log, "n…@example.test has no account") {
		t.Errorf("the server's log: %s", log)
	}

	// An email taken away from a person no longer opens them.
	if err := f.in.SetEmail(f.one, ""); err != nil {
		t.Fatal(err)
	}
	if reply, token, _ := f.knock(access.Header, f.team.TokenFor(emailOne)); reply.State != AccessNoAccount || token != "" {
		t.Errorf("an email that was taken away: state %q, cookie %v", reply.State, token != "")
	}
}

func TestWithNoAccessTokenTheDoorDoesNothingAndTheCardStillWorks(t *testing.T) {
	for name, on := range map[string]bool{"Access on": true, "Access off": false} {
		f := newAccessFixture(t, on)
		reply, token, rec := f.knock()
		if rec.Code != http.StatusOK || reply.State != AccessNone || token != "" {
			t.Errorf("%s, no token: status %d, state %q, cookie %v", name, rec.Code, reply.State, token != "")
		}
		// The password door is as it was.
		token, rec = f.signIn(f.one, passwordOne)
		if rec.Code != http.StatusOK || token == "" {
			t.Errorf("%s: the password door answered %d", name, rec.Code)
		}
		var me SessionReply
		if rec := f.do("GET", Prefix+"session", token, ""); json.Unmarshal(rec.Body.Bytes(), &me) != nil || me.Session.Method != signin.MethodPassword {
			t.Errorf("%s: the password session's method is %q", name, me.Session.Method)
		}
	}

	// Off, even a good token does nothing.
	f := newAccessFixture(t, false)
	if reply, token, _ := f.knock(access.Header, f.team.TokenFor(emailOne)); reply.State != AccessNone || token != "" {
		t.Errorf("Access off, a good token: state %q, cookie %v", reply.State, token != "")
	}
	if n := f.team.Fetches.Load(); n != 0 {
		t.Errorf("Access off, and the team's keys were fetched %d times", n)
	}
}

func TestWhenTheKeysCannotBeFetchedTheDoorSaysSoAndOpensNothing(t *testing.T) {
	f := newAccessFixture(t, true)
	f.team.Down.Store(true)
	_, token, rec := f.knock(access.Header, f.team.TokenFor(emailOne))
	var body ErrorBody
	json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusServiceUnavailable || body.Code != "access_unavailable" || token != "" {
		t.Errorf("status %d, code %q, cookie %v", rec.Code, body.Code, token != "")
	}
}

func TestADisabledPersonIsNotSignedInThroughAccess(t *testing.T) {
	f := newAccessFixture(t, true)
	s, err := f.in.Store(f.one)
	if err != nil {
		t.Fatal(err)
	}
	if err := signin.Disable(s, time.Now()); err != nil {
		t.Fatal(err)
	}
	s.Close()
	_, token, rec := f.knock(access.Header, f.team.TokenFor(emailOne))
	var body ErrorBody
	json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusForbidden || body.Code != "disabled" || token != "" {
		t.Errorf("status %d, code %q, cookie %v", rec.Code, body.Code, token != "")
	}
	// The refusal is in their log, under the Access action.
	found := false
	for _, e := range f.entries(f.one) {
		found = found || (e.Action == accessAction && e.Outcome == audit.OutcomeRefused)
	}
	if !found {
		t.Error("the refusal is not in the disabled person's audit log")
	}
}

func TestSigningOutSaysWhereToLeaveCloudflare(t *testing.T) {
	f := newAccessFixture(t, true)
	proof := f.team.TokenFor(emailOne)
	_, token, _ := f.knock(access.Header, proof)
	var out SignedOutReply
	rec := f.do("DELETE", Prefix+"session", token, "", access.Header, proof)
	if json.Unmarshal(rec.Body.Bytes(), &out) != nil || !out.SignedOut || out.LeaveTo != "/cdn-cgi/access/logout" {
		t.Errorf("signing out through Access: %d %s", rec.Code, rec.Body)
	}
	if rec := f.do("GET", Prefix+"session", token, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("the session still opens after sign-out: %d", rec.Code)
	}

	// A request that did not come through Access is sent nowhere, and so
	// is every request when Access is off.
	token, _ = f.signIn(f.one, passwordOne)
	out = SignedOutReply{}
	if rec := f.do("DELETE", Prefix+"session", token, ""); json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.LeaveTo != "" {
		t.Errorf("signing out with no Access token: %s", rec.Body)
	}
	off := newAccessFixture(t, false)
	token, _ = off.signIn(off.one, passwordOne)
	out = SignedOutReply{}
	if rec := off.do("DELETE", Prefix+"session", token, "", access.Header, proof); json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.LeaveTo != "" {
		t.Errorf("signing out with Access off: %s", rec.Body)
	}
}
