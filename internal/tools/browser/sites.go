package browser

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"github.com/jonathanmkosar/keystone/internal/atrest"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tools/browser/guard"
)

// Signed-in sites (P10-09): the sites a person lists, in browser_sites in
// their own database, and each site's kept cookies, sealed in their own
// files folder, one file a site. The file is always sealed with the
// person's files key (P15-06), derived from their own data key, whether
// their folder is sealed or not: a plain person's file is sealed once, a
// sealed person's twice (the folder seals what it is given). So a kept
// cookie's value is never on disk in plain text, and another person's file
// does not open with this person's keys (fixed rule 1).

// Site is one of the person's signed-in sites.
type Site struct {
	ID     string `json:"id"`
	Domain string `json:"domain"`
	// Sensitive holds any chat that reads the site for sensitive content.
	Sensitive bool `json:"sensitive"`
	// Added, SignedIn and Used are when it was listed, last signed in
	// through the sign-in view, and last used by the agent. Empty is never.
	Added    string `json:"added"`
	SignedIn string `json:"signed_in"`
	Used     string `json:"used"`
	// P10-10: Password says the person saved a password for the site (its
	// value is in their vault, and no route gives it back), and SignIn
	// whether the agent's browser signs in with it by itself (self) or asks
	// first (ask).
	Password bool   `json:"password"`
	SignIn   string `json:"signin"`
}

// Cookie is one cookie as the browser holds it, with its value: what a
// site's sealed file keeps. Expires is seconds since 1970, zero or less for
// a cookie that ends with the browser's session.
type Cookie struct {
	Name     string  `json:"name"`
	Value    string  `json:"value"`
	Domain   string  `json:"domain"`
	Path     string  `json:"path"`
	Expires  float64 `json:"expires"`
	Secure   bool    `json:"secure"`
	HTTPOnly bool    `json:"http_only"`
	SameSite string  `json:"same_site,omitempty"`
}

// keptFolder is the folder, inside the person's files folder, that holds
// the sealed files.
const keptFolder = "browser-sites"

// ErrNoSite says the person has no site of that id.
var ErrNoSite = errors.New("there is no signed-in site of that id")

func stampNow() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

func newSiteID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// Sites returns the person's signed-in sites, by domain.
func Sites(ctx context.Context, s *tenant.Store) ([]Site, error) {
	rows, err := s.DB().QueryContext(ctx, "SELECT id, domain, sensitive, added_at, signed_in_at, used_at, signin FROM browser_sites ORDER BY domain")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Site
	for rows.Next() {
		var x Site
		if err := rows.Scan(&x.ID, &x.Domain, &x.Sensitive, &x.Added, &x.SignedIn, &x.Used, &x.SignIn); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return withPasswords(s, out), rows.Err()
}

func domainsOf(sites []Site) []string {
	out := make([]string, 0, len(sites))
	for _, x := range sites {
		out = append(out, x.Domain)
	}
	return out
}

func siteByID(ctx context.Context, s *tenant.Store, id string) (Site, error) {
	var x Site
	err := s.DB().QueryRowContext(ctx, "SELECT id, domain, sensitive, added_at, signed_in_at, used_at, signin FROM browser_sites WHERE id = ?", id).
		Scan(&x.ID, &x.Domain, &x.Sensitive, &x.Added, &x.SignedIn, &x.Used, &x.SignIn)
	if errors.Is(err, sql.ErrNoRows) {
		return Site{}, ErrNoSite
	}
	if err == nil {
		x.Password = hasPasswords(s)[passwordName(x.Domain)] // P10-10
	}
	return x, err
}

// AddSite lists a site for the person: a main domain (guard.CheckSite). A
// site already listed is returned as it is.
func AddSite(ctx context.Context, s *tenant.Store, domain string) (Site, error) {
	d, err := guard.CheckSite(domain)
	if err != nil {
		return Site{}, err
	}
	id, err := newSiteID()
	if err != nil {
		return Site{}, err
	}
	if _, err := s.DB().ExecContext(ctx, "INSERT INTO browser_sites(id, domain, added_at) VALUES(?, ?, ?) ON CONFLICT(domain) DO NOTHING", id, d, stampNow()); err != nil {
		return Site{}, err
	}
	var got string
	if err := s.DB().QueryRowContext(ctx, "SELECT id FROM browser_sites WHERE domain = ?", d).Scan(&got); err != nil {
		return Site{}, err
	}
	return siteByID(ctx, s, got)
}

// SetSensitive switches whether a site holds the chats that read it.
func SetSensitive(ctx context.Context, s *tenant.Store, id string, on bool) (Site, error) {
	res, err := s.DB().ExecContext(ctx, "UPDATE browser_sites SET sensitive = ? WHERE id = ?", on, id)
	if err != nil {
		return Site{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Site{}, ErrNoSite
	}
	return siteByID(ctx, s, id)
}

// ForgetSite removes a site's sealed file and then its row. It signs the
// person out of nothing at the site itself.
func ForgetSite(ctx context.Context, s *tenant.Store, id string) (Site, error) {
	x, err := siteByID(ctx, s, id)
	if err != nil {
		return Site{}, err
	}
	if err := dropKept(s, x.ID); err != nil {
		return Site{}, fmt.Errorf("the site's kept sign-in could not be removed: %w", err)
	}
	if err := removePasswordOf(ctx, s, x.Domain); err != nil { // P10-10: the saved password goes with it
		return Site{}, err
	}
	if _, err := s.DB().ExecContext(ctx, "DELETE FROM browser_sites WHERE id = ?", x.ID); err != nil {
		return Site{}, err
	}
	return x, nil
}

func markSignedIn(ctx context.Context, s *tenant.Store, id string) {
	s.DB().ExecContext(ctx, "UPDATE browser_sites SET signed_in_at = ? WHERE id = ?", stampNow(), id)
}

func markUsed(ctx context.Context, s *tenant.Store, domain string) {
	s.DB().ExecContext(ctx, "UPDATE browser_sites SET used_at = ? WHERE domain = ?", stampNow(), domain)
}

// filesKeys are the person's at-rest keys, from the subkey their vault
// gives for atrest.Purpose: the same files key P15-06 seals their files
// with, for a plain person too.
func filesKeys(s *tenant.Store) (*atrest.Keys, error) {
	if s == nil || s.Secrets() == nil {
		return nil, errors.New("the person's keys are not known")
	}
	root, err := s.Secrets().Subkey(atrest.Purpose)
	if err != nil {
		return nil, err
	}
	return atrest.Derive(root, s.TenantID())
}

// keptFile is what a site's sealed file holds, once opened.
type keptFile struct {
	Version int      `json:"version"`
	Tenant  string   `json:"tenant"`
	Site    string   `json:"site"`
	Cookies []Cookie `json:"cookies"`
}

func keptName(id string) string { return keptFolder + "/" + id }

// keepCookies seals a site's cookies into its file, replacing what it held.
// No cookie removes the file: the site ended the sign-in.
func keepCookies(s *tenant.Store, x Site, cookies []Cookie) error {
	if len(cookies) == 0 {
		return dropKept(s, x.ID)
	}
	k, err := filesKeys(s)
	if err != nil {
		return err
	}
	plain, err := json.Marshal(keptFile{Version: 1, Tenant: s.TenantID(), Site: x.Domain, Cookies: cookies})
	if err != nil {
		return err
	}
	sealed, err := k.SealFile(plain)
	clear(plain)
	if err != nil {
		return err
	}
	f := s.FilesFolder()
	if err := f.MkdirAll(keptFolder, 0o700); err != nil {
		return err
	}
	if err := f.WriteFile(keptName(x.ID)+".new", sealed, 0o600); err != nil {
		return err
	}
	return f.Rename(keptName(x.ID)+".new", keptName(x.ID))
}

// keptCookies opens a site's sealed file. A cookie that has expired, or is
// not for the site's names, is left out. No file is no cookie; a file that
// does not open with this person's keys is an error.
func keptCookies(s *tenant.Store, x Site) ([]Cookie, error) {
	raw, err := s.FilesFolder().ReadFile(keptName(x.ID))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	k, err := filesKeys(s)
	if err != nil {
		return nil, err
	}
	plain, err := k.OpenFile(raw)
	if err != nil {
		return nil, err
	}
	var kf keptFile
	err = json.Unmarshal(plain, &kf)
	clear(plain)
	if err != nil || kf.Version != 1 || kf.Tenant != s.TenantID() || kf.Site != x.Domain {
		return nil, errors.New("a kept sign-in does not read as this person's for this site")
	}
	now := float64(time.Now().Unix())
	var out []Cookie
	for _, c := range kf.Cookies {
		if (c.Expires > 0 && c.Expires < now) || !guard.UnderSite(c.Domain, x.Domain) {
			continue
		}
		out = append(out, c)
	}
	return out, nil
}

// dropKept removes a site's sealed file, if there is one.
func dropKept(s *tenant.Store, id string) error {
	f := s.FilesFolder()
	for _, name := range []string{keptName(id), keptName(id) + ".new"} {
		if err := f.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// bySite sorts cookies into the listed sites they are for. A cookie of no
// listed site is left out: it is never kept.
func bySite(cookies []Cookie, sites []Site) map[string][]Cookie {
	domains := domainsOf(sites)
	out := map[string][]Cookie{}
	for _, c := range cookies {
		if d := guard.SiteOf(c.Domain, domains); d != "" {
			out[d] = append(out[d], c)
		}
	}
	return out
}

// digest names a set of cookies, so a file is written only when they
// changed. It is kept in memory only.
func digest(cookies []Cookie) [32]byte {
	sorted := append([]Cookie(nil), cookies...)
	sort.Slice(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		return a.Domain+"\x00"+a.Path+"\x00"+a.Name < b.Domain+"\x00"+b.Path+"\x00"+b.Name
	})
	raw, _ := json.Marshal(sorted)
	sum := sha256.Sum256(raw)
	clear(raw)
	return sum
}

// names are the cookies' names, for the audit log: never a value.
func names(cookies []Cookie) []string {
	out := make([]string, 0, len(cookies))
	seen := map[string]bool{}
	for _, c := range cookies {
		if !seen[c.Name] {
			seen[c.Name] = true
			out = append(out, c.Name)
		}
	}
	sort.Strings(out)
	return out
}

// hostOf is the host of an address, or "" when it has none.
func hostOf(address string) string {
	rest, ok := strings.CutPrefix(address, "https://")
	if !ok {
		if rest, ok = strings.CutPrefix(address, "http://"); !ok {
			return ""
		}
	}
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	if i := strings.LastIndex(rest, "@"); i >= 0 {
		rest = rest[i+1:]
	}
	if strings.HasPrefix(rest, "[") {
		if i := strings.Index(rest, "]"); i >= 0 {
			return strings.ToLower(rest[1:i])
		}
	}
	if i := strings.LastIndex(rest, ":"); i >= 0 {
		rest = rest[:i]
	}
	return strings.ToLower(rest)
}
