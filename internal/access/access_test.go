package access_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jonathanmkosar/keystone/internal/access"
	"github.com/jonathanmkosar/keystone/internal/access/accesstest"
)

const person = "wren.calloway@example.test"

func team(t *testing.T) (*accesstest.Team, *access.Verifier) {
	t.Helper()
	tm, err := accesstest.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tm.Close)
	v, err := tm.Verifier(tm.Options())
	if err != nil {
		t.Fatal(err)
	}
	return tm, v
}

func TestAValidTokenNamesItsPerson(t *testing.T) {
	tm, v := team(t)
	claims := tm.Claims("Wren.Calloway@Example.Test")
	id, err := v.Verify(context.Background(), tm.Token(claims))
	if err != nil {
		t.Fatal(err)
	}
	if id.Email != person {
		t.Errorf("the email is %q, want it in lower case, %q", id.Email, person)
	}
	if want := time.Unix(claims["exp"].(int64), 0).UTC(); !id.Expires.Equal(want) {
		t.Errorf("the token ends at %s, want %s", id.Expires, want)
	}
	if id.Subject == "" {
		t.Error("the subject was not read")
	}

	// The audience may also be one string, not a list.
	claims["aud"] = accesstest.Audience
	if _, err := v.Verify(context.Background(), tm.Token(claims)); err != nil {
		t.Errorf("an audience written as one string was refused: %v", err)
	}
}

func TestATokenThatIsNotAGoodProofIsRefused(t *testing.T) {
	tm, v := team(t)
	good := func() map[string]any { return tm.Claims(person) }
	with := func(key string, value any) map[string]any {
		c := good()
		if value == nil {
			delete(c, key)
		} else {
			c[key] = value
		}
		return c
	}
	forged, err := tm.Forged(good())
	if err != nil {
		t.Fatal(err)
	}
	whole := tm.Token(good())
	parts := strings.Split(whole, ".")
	// The claims of another person under the signature of this one.
	swapped := parts[0] + "." + strings.Split(tm.Token(tm.Claims("someone.else@example.test")), ".")[1] + "." + parts[2]
	past, future := time.Now().Add(-time.Hour).Unix(), time.Now().Add(time.Hour).Unix()

	for name, token := range map[string]string{
		"a bad signature":                    forged,
		"claims changed after signing":       swapped,
		"no signature, under alg none":       tm.Unsigned(good()),
		"a wrong audience":                   tm.Token(with("aud", []string{"another-application's-tag"})),
		"no audience":                        tm.Token(with("aud", nil)),
		"a wrong issuer":                     tm.Token(with("iss", "https://another-team.example.test")),
		"an issuer with a slash after it":    tm.Token(with("iss", tm.Issuer()+"/")),
		"an expired token":                   tm.Token(with("exp", past)),
		"no expiry":                          tm.Token(with("exp", nil)),
		"a token not yet in force":           tm.Token(with("nbf", future)),
		"a token issued in the future":       tm.Token(with("iat", future)),
		"the team's own token, not an app's": tm.Token(with("type", "org")),
		"a service token, with no email":     tm.Token(with("email", nil)),
		"an email that is not one":           tm.Token(with("email", "wren.calloway")),
		"two parts":                          parts[0] + "." + parts[1],
		"not a token at all":                 "kss_nothing",
		"a token too long to be one":         whole + strings.Repeat("A", 20<<10),
	} {
		id, err := v.Verify(context.Background(), token)
		if !errors.Is(err, access.ErrRefused) {
			t.Errorf("%s: got %v and %+v, want it refused", name, err, id)
		}
		if id != (access.Identity{}) {
			t.Errorf("%s: a refused token still named %+v", name, id)
		}
	}

	if _, err := v.Verify(context.Background(), ""); !errors.Is(err, access.ErrNoToken) {
		t.Errorf("no token: got %v, want ErrNoToken", err)
	}
}

func TestTheClockMayDifferByTheLeewayAndNoMore(t *testing.T) {
	tm, v := team(t)
	claims := tm.Claims(person)
	claims["exp"] = time.Now().Add(-10 * time.Second).Unix() // inside the 30s leeway
	if _, err := v.Verify(context.Background(), tm.Token(claims)); err != nil {
		t.Errorf("a token ten seconds past its end was refused inside the leeway: %v", err)
	}
	v.Now = func() time.Time { return time.Now().UTC().Add(time.Minute) }
	if _, err := v.Verify(context.Background(), tm.Token(claims)); !errors.Is(err, access.ErrRefused) {
		t.Errorf("a token past its end and the leeway: got %v, want it refused", err)
	}
}

func TestKeysAreKeptAndFetchedAgainWhenOld(t *testing.T) {
	tm, v := team(t)
	clock := time.Now().UTC()
	v.Now = func() time.Time { return clock }
	token := tm.TokenFor(person)
	for range 3 {
		if _, err := v.Verify(context.Background(), token); err != nil {
			t.Fatal(err)
		}
	}
	if n := tm.Fetches.Load(); n != 1 {
		t.Errorf("three checks fetched the keys %d times, want once", n)
	}

	// A token that names a key nobody has sets off one more fetch, and then
	// no more until signin.access_keys_retry_after has passed.
	unknownKid := tm.TokenUnderKid("a-key-nobody-has", tm.Claims(person))
	for range 5 {
		if _, err := v.Verify(context.Background(), unknownKid); !errors.Is(err, access.ErrRefused) {
			t.Fatalf("a token under an unknown key: got %v, want it refused", err)
		}
	}
	if n := tm.Fetches.Load(); n != 1 {
		t.Errorf("unknown keys inside the retry time fetched %d times in all, want still once", n)
	}
	clock = clock.Add(2 * time.Minute)
	for range 5 {
		v.Verify(context.Background(), unknownKid)
	}
	if n := tm.Fetches.Load(); n != 2 {
		t.Errorf("unknown keys after the retry time fetched %d times in all, want twice", n)
	}

	// Past signin.access_keys_cache the keys are fetched again.
	clock = clock.Add(2 * time.Hour)
	if _, err := v.Verify(context.Background(), token); err != nil {
		t.Fatal(err)
	}
	if n := tm.Fetches.Load(); n != 3 {
		t.Errorf("a check with old keys fetched %d times in all, want three", n)
	}
}

func TestOldKeysAreNotUsedWhenTheTeamCannotBeReached(t *testing.T) {
	tm, v := team(t)
	clock := time.Now().UTC()
	v.Now = func() time.Time { return clock }
	token := tm.TokenFor(person)
	if _, err := v.Verify(context.Background(), token); err != nil {
		t.Fatal(err)
	}
	tm.Down.Store(true)
	if _, err := v.Verify(context.Background(), token); err != nil {
		t.Errorf("kept keys were not used while they were fresh: %v", err)
	}
	clock = clock.Add(2 * time.Hour)
	if _, err := v.Verify(context.Background(), token); !errors.Is(err, access.ErrKeys) {
		t.Errorf("with keys too old and the team down: got %v, want ErrKeys", err)
	}
	before := tm.Fetches.Load()
	if _, err := v.Verify(context.Background(), token); !errors.Is(err, access.ErrKeys) {
		t.Errorf("a second check at once: got %v, want ErrKeys", err)
	}
	if tm.Fetches.Load() != before {
		t.Error("a failed fetch was tried again before the retry time")
	}
	tm.Down.Store(false)
	clock = clock.Add(2 * time.Minute)
	if _, err := v.Verify(context.Background(), token); err != nil {
		t.Errorf("the team is back and the token is still refused: %v", err)
	}
}

func TestTokenOfReadsTheHeaderThenTheCookieAndNeverTheEmailHeader(t *testing.T) {
	r := httptest.NewRequest("POST", "/api/v1/session/access", nil)
	r.Header.Set("Cf-Access-Authenticated-User-Email", person)
	if got := access.TokenOf(r); got != "" {
		t.Errorf("the plain email header was read as a token: %q", got)
	}
	r.AddCookie(&http.Cookie{Name: access.Cookie, Value: "from-the-cookie"})
	if got := access.TokenOf(r); got != "from-the-cookie" {
		t.Errorf("the cookie's token is %q", got)
	}
	r.Header.Set(access.Header, "from-the-header")
	if got := access.TokenOf(r); got != "from-the-header" {
		t.Errorf("with both, the token is %q, want the header's", got)
	}
}

func TestOptions(t *testing.T) {
	values := map[string]string{
		"signin.access":                  "true",
		"signin.access_team_domain":      " https://Example-Team.cloudflareaccess.test/ ",
		"signin.access_audience":         accesstest.Audience,
		"signin.access_keys_cache":       "1h",
		"signin.access_keys_retry_after": "1m",
		"signin.access_keys_timeout":     "5s",
		"signin.access_clock_leeway":     "30s",
		"signin.access_sign_out_path":    "/cdn-cgi/access/logout",
	}
	get := func(k string) (string, bool) { v, ok := values[k]; return v, ok }
	o, err := access.ReadOptions(get)
	if err != nil {
		t.Fatal(err)
	}
	if o.TeamDomain != "example-team.cloudflareaccess.test" {
		t.Errorf("the team domain was tidied to %q", o.TeamDomain)
	}
	if err := o.Ready(); err != nil {
		t.Errorf("good options are not ready: %v", err)
	}

	// On with a value missing is not ready, and is not an error to read.
	for key, bad := range map[string]string{
		"signin.access":             "false",
		"signin.access_team_domain": "",
		"signin.access_audience":    "",
	} {
		keep := values[key]
		values[key] = bad
		o, err := access.ReadOptions(get)
		if err != nil {
			t.Errorf("%s=%q could not be read: %v", key, bad, err)
		} else if o.Ready() == nil {
			t.Errorf("%s=%q is ready", key, bad)
		}
		if _, err := access.New(o); err == nil {
			t.Errorf("%s=%q made a verifier", key, bad)
		}
		values[key] = keep
	}
	values["signin.access_team_domain"] = "example-team.cloudflareaccess.test/somewhere?else"
	if o, _ := access.ReadOptions(get); o.Ready() == nil {
		t.Error("a team domain with a path is ready")
	}
	values["signin.access_team_domain"] = "example-team.cloudflareaccess.test"

	// The sign-out path is a path on this site, or empty.
	for _, path := range []string{"https://elsewhere.example.test/", "//elsewhere.example.test", "/\\elsewhere", "logout"} {
		values["signin.access_sign_out_path"] = path
		if _, err := access.ReadOptions(get); err == nil {
			t.Errorf("the sign-out path %q was taken", path)
		}
	}
	values["signin.access_sign_out_path"] = ""
	if _, err := access.ReadOptions(get); err != nil {
		t.Errorf("an empty sign-out path was refused: %v", err)
	}
}
