package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"keystone/internal/knowledge/recall"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/internal/tools"
	"keystone/internal/tools/browser/guard"
	"keystone/settings"
)

// The agent on a signed-in site (P10-09). The browser of a person who
// listed sites starts with their kept cookies, set before the first page,
// unless the chat is a background task's or a scheduled run's and
// agents.browser_sites_unattended is off. A result from a signed-in site
// says so in its first line. Every click and every typing on one asks,
// whatever the policy, but a plain link, a tab or a menu that sends no form,
// and typing into a search field (P10-11, browse.go): the turn asks
// SiteForCall which site a call acts on
// and gives approval.Decide SignedIn, and the call itself runs only if it
// was decided for the site its page is on when it runs. A sensitive site
// holds the chat that reads it (fixed rule 3). After each call the listed
// sites' cookies are kept, sealed, when they changed.

// KeySitesUnattended is the person's switch for scheduled runs and
// background tasks.
const KeySitesUnattended = "agents.browser_sites_unattended"

// defaultSignInIdle is agents.browser_signin_idle as shipped, for options
// that do not set it, as a test's do not.
const defaultSignInIdle = 10 * time.Minute

// signedInLine is how a result from a signed-in site says so.
func signedInLine(site string) string { return fmt.Sprintf("Signed in to %s as you.", site) }

// SignedInWhy is the sentence an approval card gives for a call on a
// signed-in site.
func SignedInWhy(site string) string {
	return fmt.Sprintf("Asking because the agent's browser is signed in to %s as you, so every click and every typing there asks, whatever you have set.", site)
}

// SignedInSummary says on the approval card what a click or a typing on a
// signed-in site will do, naming the site and that the agent acts as the
// person there.
func SignedInSummary(tool string, input json.RawMessage, site string) string {
	var x args
	json.Unmarshal(input, &x)
	what := fmt.Sprintf("element %d", x.Element)
	if l := clip(x.Label, 80); l != "" {
		what = fmt.Sprintf("“%s” (element %d)", l, x.Element)
	}
	if tool == TypeName {
		return fmt.Sprintf("Type “%s” into %s on %s, signed in as you.", clip(x.Text, 120), what, site)
	}
	return fmt.Sprintf("Click %s on %s, signed in as you.", what, site)
}

// The pools Add made: by registry, for the turn's question, and the last
// one, for the routes, which the server makes once.
var (
	registries sync.Map // *tools.Registry → *Pool
	live       atomic.Pointer[Pool]
)

func rememberPool(r *tools.Registry, p *Pool) {
	registries.Store(r, p)
	live.Store(p)
}

func forgetPool(p *Pool) {
	live.CompareAndSwap(p, nil)
	registries.Range(func(k, v any) bool {
		if v == p {
			registries.Delete(k)
		}
		return true
	})
}

func poolOf(r *tools.Registry) *Pool {
	if v, ok := registries.Load(r); ok {
		return v.(*Pool)
	}
	return nil
}

func decidedKey(tenantID, chatID, callID string) string {
	return tenantID + "\x00" + chatID + "\x00" + callID
}

// SiteForCall says which signed-in site a call of browser_click or
// browser_type would act on, from the page the person's browser shows for
// the chat now, or "" when it is on none. It notes the answer, and the call
// later runs only if its page is still on that site (or on none). The turn
// gives approval.Decide SignedIn when it is not "". r is the registry the
// browser's tools were added to.
func SiteForCall(ctx context.Context, r *tools.Registry, s *tenant.Store, chatID, callID, tool string) string {
	if (tool != ClickName && tool != TypeName) || s == nil {
		return ""
	}
	p := poolOf(r)
	if p == nil {
		return ""
	}
	return p.SiteForCall(ctx, s, chatID, callID)
}

// SiteForCall is the package's SiteForCall for this pool's browsers.
func (p *Pool) SiteForCall(ctx context.Context, s *tenant.Store, chatID, callID string) string {
	site := ""
	if sess := p.existing(s.TenantID()); sess != nil {
		sess.mu.Lock()
		if sess.b != nil && sess.view == nil && sess.owner == chatID && sess.mode != modePlain {
			pctx, cancel := context.WithTimeout(ctx, p.o.PageTimeout)
			if pg, err := sess.b.Page(pctx, -1); err == nil {
				site = guard.SiteOf(hostOf(pg.URL), domainsOf(sess.sites))
			}
			cancel()
		}
		sess.mu.Unlock()
	}
	p.mu.Lock()
	if len(p.decided) > 4096 {
		p.decided = map[string]string{}
	}
	p.decided[decidedKey(s.TenantID(), chatID, callID)] = site
	p.mu.Unlock()
	return site
}

// takeDecided returns the site a call was decided for, and forgets it.
func (p *Pool) takeDecided(tenantID, chatID, callID string) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	k := decidedKey(tenantID, chatID, callID)
	site, ok := p.decided[k]
	delete(p.decided, k)
	return site, ok
}

// pageSite is the signed-in site the person's tab shows, or "" when it
// shows none or the browser holds no sign-in. An error says the page could
// not be read.
func pageSite(ctx context.Context, sess *person) (string, error) {
	if sess.b == nil || sess.mode == modePlain || len(sess.sites) == 0 {
		return "", nil
	}
	pg, err := sess.b.Page(ctx, -1)
	if err != nil {
		return "", err
	}
	return guard.SiteOf(hostOf(pg.URL), domainsOf(sess.sites)), nil
}

// checkSites are the sites whose cookies pass as asked for: the listed
// ones, when the browser holds their sign-ins.
func (sess *person) checkSites() []string {
	if sess.mode == modePlain {
		return nil
	}
	return domainsOf(sess.sites)
}

// markFor opens a result's first line on a signed-in site.
func (c *call) markFor(pg Page) string {
	if site := c.signedInSite(pg); site != "" {
		return signedInLine(site) + " "
	}
	return ""
}

// signedInSite is the signed-in site a page is on, or "": a listed site
// the person has signed in to through the sign-in view. A listed site with
// no sign-in yet still asks for every click and typing, but a result does
// not say the browser is signed in there.
func (c *call) signedInSite(pg Page) string {
	if c.sess == nil || c.sess.mode == modePlain {
		return ""
	}
	return guard.SiteOf(hostOf(pg.URL), signedInDomains(c.sess.sites))
}

// signedInDomains are the listed sites the person has signed in to.
func signedInDomains(sites []Site) []string {
	var out []string
	for _, x := range sites {
		if x.SignedIn != "" {
			out = append(out, x.Domain)
		}
	}
	return out
}

// askSignIn adds to a refusal of a sign-in's field or button how the agent
// signs in: with browser_sign_in, for the site the page is on. Until P10-25
// it told the model to send the person to Settings, and only on a listed
// site; on any other the model read "the browser never signs in" and told
// the person so.
func (c *call) askSignIn(err error, e guard.Element) error {
	kind := guard.Kind(e)
	if !(signInKind(kind) || (kind == "button" && e.InPasswordForm)) {
		return err
	}
	site := c.site
	if site == "" && c.b != nil {
		if pg, perr := c.b.Page(context.Background(), -1); perr == nil {
			site = guard.MainDomain(hostOf(pg.URL))
		}
	}
	if site == "" {
		return err
	}
	return fmt.Errorf("%s. %s", strings.TrimSuffix(err.Error(), "."), signInHow(site))
}

// signInKind says an element of this kind is part of a sign-in.
func signInKind(kind string) bool {
	return kind == "password field" || kind == "sign-in field" || kind == "one-time code field"
}

// signInHow tells the model how a sign-in on a site's page is made.
func signInHow(site string) string {
	return fmt.Sprintf("To sign in here, call %s with {\"site\":\"%s\"}, and with the username and password if the person wrote them in this chat: Keystone types them. With neither, a saved sign-in is used or the person is asked on a card", SignInName, site)
}

// notDecided refuses a click or a typing on a signed-in site that was not
// decided as one there: the page moved after the turn asked.
func notDecided(site string) error {
	return fmt.Errorf("the page is on %s now, where the agent's browser is signed in as the person, and this call was not asked about as one there, so it was not made. Read the page again with browser_read; the next click or typing there asks the person", site)
}

// wantSignIn says whether a call of this chat gets the person's kept
// sign-ins: always, unless the chat is a background task's or a scheduled
// run's work chat and agents.browser_sites_unattended is off. A chat whose
// kind cannot be read gets none.
func (p *Pool) wantSignIn(ctx context.Context, s *tenant.Store, chatID string) bool {
	var task bool
	if err := s.DB().QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM jobs WHERE work_chat_id = ?)", chatID).Scan(&task); err != nil {
		return false
	}
	if !task {
		return true
	}
	return p.o.SitesUnattended(ctx, s)
}

// unattendedInSettings reads agents.browser_sites_unattended. A switch that
// cannot be read is off.
func unattendedInSettings(ctx context.Context, s *tenant.Store) bool {
	regOnce.Do(func() { reg, regErr = settings.Registry() })
	if regErr != nil {
		return false
	}
	v, err := tenantsettings.Get(ctx, s, reg, KeySitesUnattended)
	if err != nil {
		return false
	}
	on, err := strconv.ParseBool(strings.TrimSpace(v))
	return err == nil && on
}

// setKept sets the kept cookies of the person's sites in a browser that has
// just started, notes what each site's file holds, and proves the browser
// holds no cookie of another site. A file that does not open with this
// person's keys is left out.
func setKept(ctx context.Context, s *tenant.Store, b Browser, sites []Site, kept map[string][32]byte) error {
	var all []Cookie
	for _, x := range sites {
		c, err := keptCookies(s, x)
		if err != nil {
			continue
		}
		kept[x.Domain] = digest(c)
		all = append(all, c...)
	}
	if len(all) > 0 {
		if err := b.SetCookies(ctx, all); err != nil {
			return err
		}
	}
	clear(all)
	got, err := b.Cookies(ctx)
	if err != nil {
		return err
	}
	return guard.CheckCookiesFor(got, nil, domainsOf(sites))
}

// keepSignIns keeps the cookies of each signed-in site the browser holds,
// and of the site also names (the sign-in view's), sealed, where they
// changed since they were last kept, and returns the names kept by site. A
// site forgotten meanwhile is not kept, nor one never signed in to. The
// caller holds sess.mu.
func (p *Pool) keepSignIns(ctx context.Context, s *tenant.Store, sess *person, also string) (map[string][]string, error) {
	if sess.b == nil || sess.mode == modePlain || len(sess.sites) == 0 {
		return nil, nil
	}
	now, err := Sites(ctx, s)
	if err != nil {
		return nil, err
	}
	listed := map[string]bool{}
	for _, x := range now {
		listed[x.ID] = x.SignedIn != "" || x.ID == also
	}
	all, err := sess.b.AllCookies(ctx)
	if err != nil {
		return nil, err
	}
	groups := bySite(all, sess.sites)
	clear(all)
	out := map[string][]string{}
	var first error
	for _, x := range sess.sites {
		if !listed[x.ID] {
			continue
		}
		c := groups[x.Domain]
		if len(c) > 0 {
			out[x.Domain] = names(c)
		}
		d := digest(c)
		if old, ok := sess.kept[x.Domain]; ok && old == d {
			continue
		}
		if err := keepCookies(s, x, c); err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		sess.kept[x.Domain] = d
	}
	return out, first
}

// after is what follows a call that ran on a signed-in browser: the site's
// last use, the hold of a sensitive site, and the sign-ins kept.
func (p *Pool) after(ctx context.Context, c *call, out string) (string, error) {
	sess := c.sess
	if sess.b == nil || sess.mode == modePlain || len(sess.sites) == 0 {
		return out, nil
	}
	site, err := pageSite(ctx, sess)
	if err != nil {
		site = c.site
	}
	if site != "" {
		markUsed(ctx, c.in.Store, site)
		if sensitive(ctx, c.in.Store, site) {
			if err := holdForSite(ctx, c.in.Store, c.in.ChatID, site); err != nil {
				return "", fmt.Errorf("the page is on %s, which the person marked sensitive, and the chat could not be held for sensitive content, so what it shows is not given", site)
			}
		}
	}
	p.keepSignIns(ctx, c.in.Store, sess, "")
	return out, nil
}

// sensitive says whether the person marked a site sensitive. A mark that
// cannot be read is taken as sensitive.
func sensitive(ctx context.Context, s *tenant.Store, domain string) bool {
	var on bool
	if err := s.DB().QueryRowContext(ctx, "SELECT sensitive FROM browser_sites WHERE domain = ?", domain).Scan(&on); err != nil {
		return true
	}
	return on
}

// holdForSite holds the chat for sensitive content, as recalled sensitive
// content does (fixed rule 3), in the turn running in it, and notes that a
// sensitive site held it, unless the turn was held already by something
// else.
func holdForSite(ctx context.Context, s *tenant.Store, chatID, domain string) error {
	var turnID string
	if err := s.DB().QueryRowContext(ctx, "SELECT id FROM turns WHERE chat_id = ? AND status = 'running' ORDER BY created_at DESC LIMIT 1", chatID).Scan(&turnID); err != nil {
		return err
	}
	var already, mine bool
	if err := s.DB().QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM turn_recall WHERE turn_id = ? AND sensitive = 1), EXISTS (SELECT 1 FROM browser_site_holds WHERE turn_id = ?)", turnID, turnID).Scan(&already, &mine); err != nil {
		return err
	}
	if err := recall.Hold(ctx, s, turnID, chatID); err != nil {
		return err
	}
	if already && !mine {
		return nil // held by something else first
	}
	_, err := s.DB().ExecContext(ctx, "INSERT INTO browser_site_holds(turn_id, chat_id, domain, at) VALUES(?, ?, ?, ?) ON CONFLICT DO NOTHING", turnID, chatID, domain, stampNow())
	return err
}

// heldBySites returns the sensitive sites that held a chat, and whether
// they alone did: every held turn of the chat was held by one, and by
// nothing that recall kept a record of.
func heldBySites(ctx context.Context, s *tenant.Store, chatID string) ([]string, bool, error) {
	var other int
	if err := s.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM turn_recall r WHERE r.chat_id = ? AND r.sensitive = 1
		AND (r.record <> '' OR NOT EXISTS (SELECT 1 FROM browser_site_holds h WHERE h.turn_id = r.turn_id))`, chatID).Scan(&other); err != nil {
		return nil, false, err
	}
	rows, err := s.DB().QueryContext(ctx, "SELECT DISTINCT domain FROM browser_site_holds WHERE chat_id = ? ORDER BY domain", chatID)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var sites []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, false, err
		}
		sites = append(sites, d)
	}
	return sites, other == 0 && len(sites) > 0, rows.Err()
}

// heldCheck refuses a call in a held chat (P10-03): the browser sends
// addresses and words outside Keystone. A chat held by sensitive signed-in
// sites alone may still use the browser, but opens only those sites' pages.
func heldCheck(ctx context.Context, s *tenant.Store, chatID string, a guard.Action, address string) error {
	h, err := recall.Held(ctx, s, chatID)
	if err == nil && !h {
		return nil
	}
	if err != nil {
		return errors.New(held)
	}
	sites, only, err := heldBySites(ctx, s, chatID)
	if err != nil || !only {
		return errors.New(held)
	}
	if a == guard.Open {
		u, err := guard.CheckAddress(address, nil)
		if err != nil || guard.SiteOf(u.Hostname(), sites) == "" {
			return fmt.Errorf("this chat read a site the person marked sensitive (%s), so the browser opens only that site's pages in it. A new chat can open other pages", strings.Join(sites, ", "))
		}
	}
	return nil
}
