package browser

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jonathanmkosar/keystone/internal/audit"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tools/browser/guard"
)

// The person's saved sign-in for a site (P10-10). One entry a site in the
// person's own vault (P2-03), sealed with their data key: site.<domain>,
// holding the user name and the password. It is read only by the code that
// types them into the site's own pages (signinchat.go), and returned to no
// one: no route gives a password back, not even to the person. Saving it
// lists the site in Signed-in sites; Remove password deletes the entry, and
// Forget removes it with the site's cookies. Each save and removal writes
// one audit entry, naming the site and never a value.

// How the agent's browser signs in to a site with a saved password: by
// itself (the person's standing approval, as shipped) or by asking first
// each time, as any tool under the policy ask does.
const (
	SignInSelf = "self"
	SignInAsk  = "ask"
)

// Audit actions of a saved password.
const (
	ActionPasswordSaved   = "browser password saved"
	ActionPasswordRemoved = "browser password removed"
)

// The bounds of a saved sign-in, part of its shape.
const (
	maxUsername = 320
	maxPassword = 1024
)

// savedSignIn is what a site's vault entry holds.
type savedSignIn struct {
	Version  int    `json:"version"`
	Site     string `json:"site"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// passwordName is a site's entry in the vault: site.<domain>, or, for a name
// too long for the vault, site. and a digest of it.
func passwordName(domain string) string {
	n := "site." + domain
	if len(n) <= 100 {
		return n
	}
	sum := sha256.Sum256([]byte(domain))
	return "site." + hex.EncodeToString(sum[:20])
}

// checkSignIn says whether a user name and a password are ones Keystone
// keeps: not empty, within their bounds, and with no control character. Its
// error never quotes either.
func checkSignIn(username, password string) error {
	switch {
	case strings.TrimSpace(username) == "":
		return errors.New("give the user name or email the site signs you in with")
	case password == "":
		return errors.New("give the site's password")
	case utf8.RuneCountInString(username) > maxUsername:
		return errors.New("the user name is longer than a site takes")
	case len(password) > maxPassword:
		return errors.New("the password is longer than Keystone keeps")
	case !utf8.ValidString(username) || !utf8.ValidString(password):
		return errors.New("the user name or the password is not text")
	}
	for _, r := range username + password {
		if unicode.IsControl(r) {
			return errors.New("the user name or the password holds a character that cannot be typed")
		}
	}
	return nil
}

// SavePassword saves the person's user name and password for a site in
// their vault, replacing any saved before, and lists the site in Signed-in
// sites if it is not there. domain is read as a site's main domain
// (guard.CheckSite). It writes one audit entry, with the site alone.
func SavePassword(ctx context.Context, s *tenant.Store, domain, username, password string) (Site, error) {
	if err := checkSignIn(strings.TrimSpace(username), password); err != nil {
		return Site{}, err
	}
	x, err := AddSite(ctx, s, domain)
	if err != nil {
		return Site{}, err
	}
	if s.Secrets() == nil {
		return Site{}, errors.New("the person's vault is not open")
	}
	raw, err := json.Marshal(savedSignIn{Version: 1, Site: x.Domain, Username: strings.TrimSpace(username), Password: password})
	if err != nil {
		return Site{}, err
	}
	err = s.Secrets().Set(passwordName(x.Domain), string(raw))
	clear(raw)
	if err != nil {
		return Site{}, errors.New("the password could not be saved in the vault")
	}
	writeSiteEntry(ctx, s, ActionPasswordSaved, x.Domain)
	return siteByID(ctx, s, x.ID)
}

// savedPassword reads the person's saved sign-in for a site. ok is false
// when none is saved. Only the code that types it calls this.
func savedPassword(s *tenant.Store, domain string) (username, password string, ok bool, err error) {
	if s == nil || s.Secrets() == nil {
		return "", "", false, nil
	}
	raw, ok, err := s.Secrets().Get(passwordName(domain))
	if err != nil || !ok {
		return "", "", false, err
	}
	var v savedSignIn
	if err := json.Unmarshal([]byte(raw), &v); err != nil || v.Version != 1 || v.Site != domain || v.Username == "" || v.Password == "" {
		return "", "", false, errors.New("the saved sign-in does not read as one for this site")
	}
	return v.Username, v.Password, true, nil
}

// hasPasswords are the domains of the sites the person saved a password
// for, from the vault's names alone: no value is read.
func hasPasswords(s *tenant.Store) map[string]bool {
	out := map[string]bool{}
	if s == nil || s.Secrets() == nil {
		return out
	}
	names, err := s.Secrets().Names()
	if err != nil {
		return out
	}
	for _, n := range names {
		out[n] = true
	}
	return out
}

// withPasswords marks the sites the person saved a password for.
func withPasswords(s *tenant.Store, sites []Site) []Site {
	if len(sites) == 0 {
		return sites
	}
	have := hasPasswords(s)
	for i := range sites {
		sites[i].Password = have[passwordName(sites[i].Domain)]
	}
	return sites
}

// RemovePassword deletes the saved sign-in of one of the person's sites.
// Its cookies stay: a sign-in the site keeps goes on until it ends.
func RemovePassword(ctx context.Context, s *tenant.Store, id string) (Site, error) {
	x, err := siteByID(ctx, s, id)
	if err != nil {
		return Site{}, err
	}
	if err := removePasswordOf(ctx, s, x.Domain); err != nil {
		return Site{}, err
	}
	return siteByID(ctx, s, x.ID)
}

// removePasswordOf deletes a site's saved sign-in, if there is one, and
// writes its audit entry.
func removePasswordOf(ctx context.Context, s *tenant.Store, domain string) error {
	if s == nil || s.Secrets() == nil || !hasPasswords(s)[passwordName(domain)] {
		return nil
	}
	if err := s.Secrets().Delete(passwordName(domain)); err != nil {
		return errors.New("the saved password could not be removed from the vault")
	}
	writeSiteEntry(ctx, s, ActionPasswordRemoved, domain)
	return nil
}

// SetSignIn sets how the agent's browser signs in to a site with its saved
// password: SignInSelf or SignInAsk.
func SetSignIn(ctx context.Context, s *tenant.Store, id, how string) (Site, error) {
	if how != SignInSelf && how != SignInAsk {
		return Site{}, errors.New(`signin is "self" (sign in by itself) or "ask" (ask first)`)
	}
	res, err := s.DB().ExecContext(ctx, "UPDATE browser_sites SET signin = ? WHERE id = ?", how, id)
	if err != nil {
		return Site{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Site{}, ErrNoSite
	}
	return siteByID(ctx, s, id)
}

// writeSiteEntry writes one audit entry about a site: the action and the
// site's name, never a value.
func writeSiteEntry(ctx context.Context, s *tenant.Store, action, domain string) {
	received, _ := json.Marshal(struct {
		Site string `json:"site"`
	}{domain})
	reqID := audit.RequestID(ctx)
	if reqID == "" {
		reqID = audit.NewRequestID()
	}
	audit.Append(context.WithoutCancel(ctx), s, audit.Entry{Kind: audit.KindAPI, RequestID: reqID, Actor: "person", Action: action, Outcome: audit.OutcomeOK, Received: string(received)})
}

// siteFor is the site a sign-in is for: the person's listed site that covers
// the name given, the longest, or the name read as a main domain.
func siteFor(ctx context.Context, s *tenant.Store, name string) (string, error) {
	d, err := guard.CheckSite(name)
	if err != nil {
		return "", err
	}
	if sites, err := Sites(ctx, s); err == nil {
		if listed := guard.SiteOf(d, domainsOf(sites)); listed != "" {
			return listed, nil
		}
	}
	return d, nil
}

// cutName is a user name as a result shows it: its first character, and
// the shape of an email, never the whole. "ada@harbour.example" is "a…@…".
func cutName(username string) string {
	u := strings.TrimSpace(username)
	r, _ := utf8.DecodeRuneInString(u)
	if r == utf8.RuneError {
		return "…"
	}
	out := string(r) + "…"
	if strings.Contains(u, "@") {
		out += "@…"
	}
	return out
}
