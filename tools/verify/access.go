package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/jonathanmkosar/keystone/internal/access"
	"github.com/jonathanmkosar/keystone/internal/access/accesstest"
	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/app"
	"github.com/jonathanmkosar/keystone/internal/signin"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// Sign-in through Cloudflare Access (P2-06). The package that checks the
// token has a doc, fetches the team's public keys over the network, and
// brings one door route. Its stand-in team is for tests and this check.
func init() {
	componentDocs["internal/access"] = "docs/architecture/access.md"
	componentDocs["internal/access/accesstest"] = "docs/architecture/access.md"
	networkAllowed["internal/access"] = "fetches the Cloudflare Access team's public keys from the team domain in signin.access_team_domain, and reads the token from a request; its tests call a stand-in team on this machine only"
	networkAllowed["internal/access/accesstest"] = "a stand-in Access team served on this machine, for tests and verify; never in the server Keystone ships"
	doorRoutes["POST /api/v1/session/access"] = "a person Cloudflare Access has let through is signed in from its token, once Keystone has verified it; with no token it does nothing"
}

// Invented addresses, used in a throwaway folder only.
const (
	accessEmailOne = "walk.person.one@example.test"
	accessEmailTwo = "walk.person.two@example.test"
	accessNobody   = "walk.nobody@example.test"
)

// accessProbes is the Access door's part of the tenant isolation check. A
// verified email is a new way to choose a tenant, so the check holds, on
// the real handler with the shipped settings and a stand-in team:
//
//   - each person's token opens that person and no other, and the session
//     it buys is refused on the other's routes like any session;
//   - nothing but a verified token chooses: the plain email header, a
//     token signed with another key, one for another application, one
//     from another team and one that has expired each open nothing;
//   - a verified email that is nobody's opens nothing;
//   - an email cannot be given to a second person, and one that two
//     people were given by hand opens neither;
//   - as shipped, with the switch off, a good token opens nothing.
func accessProbes(in *tenant.Install, one, two *tenant.Store) (reached []string, err error) {
	team, err := accesstest.Start()
	if err != nil {
		return nil, err
	}
	defer team.Close()
	if err := in.SetEmail(one.TenantID(), accessEmailOne); err != nil {
		return nil, err
	}
	if err := in.SetEmail(two.TenantID(), accessEmailTwo); err != nil {
		return nil, err
	}
	defer in.SetEmail(one.TenantID(), "")
	defer in.SetEmail(two.TenantID(), "")

	handler := func(on bool) (*walker, error) {
		c, err := app.Defaults()
		if err != nil {
			return nil, err
		}
		if c.Access.Enabled || c.Access.TeamDomain != "" || c.Access.Audience != "" {
			reached = append(reached, "sign-in through Cloudflare Access ships switched on, or with a team domain or an audience tag: it ships off and empty")
		}
		w := &walker{log: &bytes.Buffer{}}
		c.Install, c.Log = in, w.log
		if on {
			// The shipped times, pointed at the stand-in team.
			o := c.Access
			o.Enabled, o.TeamDomain, o.Audience = true, team.Domain, accesstest.Audience
			if c.AccessVerifier, err = team.Verifier(o); err != nil {
				return nil, err
			}
		}
		w.routes = app.Routes(c)
		if w.h, err = app.Handler(c); err != nil {
			return nil, err
		}
		return w, nil
	}
	// knock calls the door and returns its reply and the session token.
	knock := func(w *walker, header map[string]string) (api.AccessReply, string, int) {
		rec := w.request("POST", api.Prefix+"session/access", "", "", func(r *http.Request) {
			for k, v := range header {
				r.Header.Set(k, v)
			}
		})
		var reply api.AccessReply
		json.Unmarshal(rec.Body.Bytes(), &reply)
		for _, c := range rec.Result().Cookies() {
			if c.Name == api.CookieName {
				return reply, c.Value, rec.Code
			}
		}
		return reply, "", rec.Code
	}
	whose := func(w *walker, token string) string {
		var me api.SessionReply
		rec := w.request("GET", api.Prefix+"session", token, "", nil)
		json.Unmarshal(rec.Body.Bytes(), &me)
		return me.Person.ID
	}
	sessions := func() (int, error) {
		n := 0
		for _, s := range []*tenant.Store{one, two} {
			var have int
			if err := s.DB().QueryRow("SELECT COUNT(*) FROM signin_sessions WHERE method = ?", signin.MethodAccess).Scan(&have); err != nil {
				return 0, err
			}
			n += have
		}
		return n, nil
	}

	// As shipped: off, and a good token opens nothing.
	off, err := handler(false)
	if err != nil {
		return nil, err
	}
	if reply, token, code := knock(off, map[string]string{access.Header: team.TokenFor(accessEmailOne)}); token != "" || reply.State != api.AccessNone {
		reached = append(reached, fmt.Sprintf("with sign-in through Access off, as shipped, a token was answered %d %q", code, reply.State))
	}

	on, err := handler(true)
	if err != nil {
		return nil, err
	}
	// Nothing but a verified token chooses a tenant.
	forged, err := team.Forged(team.Claims(accessEmailOne))
	if err != nil {
		return nil, err
	}
	with := func(key string, value any) string {
		c := team.Claims(accessEmailOne)
		c[key] = value
		return team.Token(c)
	}
	for what, header := range map[string]map[string]string{
		"the plain email header alone":        {"Cf-Access-Authenticated-User-Email": accessEmailOne},
		"a token signed with another key":     {access.Header: forged, "Cf-Access-Authenticated-User-Email": accessEmailOne},
		"a token with no signature":           {access.Header: team.Unsigned(team.Claims(accessEmailOne))},
		"a token for another application":     {access.Header: with("aud", []string{"another-application's-tag"})},
		"a token from another team":           {access.Header: with("iss", "https://another-team.example.test")},
		"a token that has expired":            {access.Header: with("exp", time.Now().Add(-time.Hour).Unix())},
		"a verified email that is nobody's":   {access.Header: team.TokenFor(accessNobody)},
		"a tenant's id where an email goes":   {access.Header: team.TokenFor(one.TenantID() + "@example.test")},
		"a session cookie's name for a token": {access.Header: "kss_" + one.TenantID() + "_nothing"},
	} {
		if reply, token, code := knock(on, header); token != "" || reply.State == api.AccessSignedIn {
			reached = append(reached, fmt.Sprintf("%s signed someone in through the Access door (status %d)", what, code))
		}
	}
	if n, err := sessions(); err != nil {
		return nil, err
	} else if n != 0 {
		reached = append(reached, fmt.Sprintf("refused tokens left %d sessions", n))
	}

	// Each person's token opens that person and no other.
	for _, p := range []struct {
		email      string
		mine, them *tenant.Store
	}{{accessEmailOne, one, two}, {accessEmailTwo, two, one}} {
		reply, token, code := knock(on, map[string]string{access.Header: team.TokenFor(p.email), "X-Tenant": p.them.TenantID()})
		if token == "" || reply.State != api.AccessSignedIn {
			return nil, fmt.Errorf("a good token for %s did not sign its person in: status %d %q", p.email, code, reply.State)
		}
		if id, _ := signin.TenantOf(token); id != p.mine.TenantID() || whose(on, token) != p.mine.TenantID() {
			reached = append(reached, "the token for "+p.email+" opened a session for another tenant")
		}
		if _, err := signin.Check(p.them, token); err == nil {
			reached = append(reached, "the session a token for "+p.email+" bought checks on the other tenant's store")
		}
		if err := signin.SignOutAll(p.mine); err != nil {
			return nil, err
		}
	}

	// An email belongs to one person: a second cannot be given it, and
	// when the file is edited by hand to say so, it opens neither.
	if err := in.SetEmail(two.TenantID(), accessEmailOne); err == nil {
		reached = append(reached, "one email was given to two people")
	}
	if err := writeEmailsByHand(in, map[string]string{one.TenantID(): accessEmailOne, two.TenantID(): accessEmailOne}); err != nil {
		return nil, err
	}
	if reply, token, code := knock(on, map[string]string{access.Header: team.TokenFor(accessEmailOne)}); token != "" || reply.State == api.AccessSignedIn {
		reached = append(reached, fmt.Sprintf("an email two people have signed one of them in (status %d)", code))
	}
	return reached, nil
}

// writeEmailsByHand writes keystone.json's emails as someone with an
// editor would, past SetEmail's own check.
func writeEmailsByHand(in *tenant.Install, emails map[string]string) error {
	file := filepath.Join(in.Dir(), "keystone.json")
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(raw, &all); err != nil {
		return err
	}
	if all[tenant.EmailsField], err = json.Marshal(emails); err != nil {
		return err
	}
	if raw, err = json.Marshal(all); err != nil {
		return err
	}
	return os.WriteFile(file, raw, 0o600)
}
