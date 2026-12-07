package browser

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jonathanmkosar/keystone/internal/audit"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tools/browser/guard"
	"github.com/jonathanmkosar/keystone/internal/tools/web"
)

// Pool keeps each person's browser: at most one at a time, with one tab,
// started on the first call and closed after the idle time. A browser's
// tab belongs to the chat that last opened a page in it; another chat must
// open its own page first.
type Pool struct {
	o      Options
	mu     sync.Mutex
	people map[string]*person
	hosts  map[string]hostVerdict
	closed bool
	// decided is the signed-in site each click or typing was decided for
	// (P10-09), by tenant, chat and call: SiteForCall writes it, the call
	// takes it.
	decided map[string]string
	// pending are the audit entries of sign-in views the idle time closed
	// with no store at hand, by tenant, written at the person's next call.
	pending map[string][]audit.Entry
	// closedHow is how each person's last sign-in view closed.
	closedHow map[string]string
	// viewAt is the page the next sign-in view of a site opens at, by
	// tenant and site: where a sign-in from the chat met a check (P10-10).
	viewAt map[string]string
	// browsed is how the turn judged each click or typing (P10-11), by
	// tenant, chat and call: LookForCall writes it, the tool's hook reads
	// it, and the call takes it.
	browsed map[string]browseNote
}

// mode is how a person's browser was started (P10-09).
type mode int

const (
	// modePlain: no kept sign-in, as P10-03 built it.
	modePlain mode = iota
	// modeSignedIn: the listed sites' kept cookies set before the first page.
	modeSignedIn
	// modeView: the sign-in view's, driven by the person alone.
	modeView
)

type person struct {
	tenantID string
	mu       sync.Mutex // one call at a time
	b        Browser
	profile  string
	owner    string // the chat whose page the tab shows
	idle     *time.Timer
	gone     bool

	// P10-09: how the browser was started, the person's sites then, the
	// block list with them taken off, what each site's sealed file holds
	// (a digest, by domain), and the sign-in view while it is open.
	mode    mode
	sites   []Site
	blocked []string
	kept    map[string][32]byte
	view    *signInView

	// browsing says a click or a typing that only browses is under way
	// (P10-11): the page may then send nothing to a signed-in site. It is
	// read by the browser's request policy, outside the person's lock.
	browsing atomic.Bool
}

type hostVerdict struct {
	err error
	at  time.Time
}

// hostCache is how long a host's verdict is kept.
const hostCache = time.Minute

// NewPool returns a pool that starts browsers with o.
func NewPool(o Options) *Pool {
	if o.SignInIdle <= 0 {
		o.SignInIdle = defaultSignInIdle
	}
	if o.SignInSteps <= 0 {
		o.SignInSteps = defaultSignInSteps // P10-10
	}
	if o.SignInWait <= 0 {
		o.SignInWait = defaultSignInWait
	}
	return &Pool{o: o, people: map[string]*person{}, hosts: map[string]hostVerdict{}, decided: map[string]string{}, pending: map[string][]audit.Entry{}, browsed: map[string]browseNote{}}
}

// Close closes every browser and removes its profile.
func (p *Pool) Close() {
	p.mu.Lock()
	p.closed = true
	all := make([]*person, 0, len(p.people))
	for _, s := range p.people {
		all = append(all, s)
	}
	p.mu.Unlock()
	for _, s := range all {
		s.mu.Lock()
		p.end(s)
		s.mu.Unlock()
	}
	forgetPool(p)
}

// Running is how many browsers the pool holds open.
func (p *Pool) Running() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.people)
}

// errClosedPool says the server is closing.
var errClosedPool = errors.New("the server is closing, so the browser was not used")

// errViewOpen says the person is signing in to a site in the browser.
var errViewOpen = errors.New("the agent's browser is in use by the person just now, so it was not used. Try again in a few minutes")

// personOf returns the person's entry, made if there is none. ok is false
// when the server is closing.
func (p *Pool) personOf(tenantID string) (*person, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil, false
	}
	sess := p.people[tenantID]
	if sess == nil {
		sess = &person{tenantID: tenantID}
		p.people[tenantID] = sess
	}
	return sess, true
}

// existing returns the person's entry, or nil when they have none.
func (p *Pool) existing(tenantID string) *person {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.people[tenantID]
}

// with runs do with the person's browser, starting one if there is none,
// and holds it for the person alone meanwhile. The idle time starts again
// after. signedIn asks for a browser with the person's kept sign-ins
// (P10-09); a browser started the other way is closed and started anew.
func (p *Pool) with(ctx context.Context, s *tenant.Store, signedIn bool, do func(*person) error) error {
	sess, ok := p.personOf(s.TenantID())
	if !ok {
		return errClosedPool
	}

	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.gone {
		// Closed while this call waited: start afresh.
		return p.with(ctx, s, signedIn, do)
	}
	if sess.view != nil {
		return errViewOpen
	}
	want := modePlain
	if signedIn {
		want = modeSignedIn
	}
	if sess.b != nil && sess.mode != want {
		p.end(sess)
		return p.with(ctx, s, signedIn, do)
	}
	if sess.idle != nil {
		sess.idle.Stop()
	}
	if sess.b == nil {
		if err := p.start(ctx, s, sess, want); err != nil {
			p.forget(sess)
			return err
		}
	}
	err := do(sess)
	if sess.b != nil {
		sess.idle = time.AfterFunc(p.o.IdleTimeout, func() { p.idleClose(sess) })
	}
	return err
}

func (p *Pool) forget(sess *person) {
	sess.gone = true
	p.mu.Lock()
	if p.people[sess.tenantID] == sess {
		delete(p.people, sess.tenantID)
	}
	p.mu.Unlock()
}

func (p *Pool) idleClose(sess *person) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.view != nil {
		return // the sign-in view keeps its own time
	}
	p.end(sess)
}

// end closes a person's browser and removes its profile. The caller holds
// sess.mu.
func (p *Pool) end(sess *person) {
	p.shut(sess)
	p.forget(sess)
}

// shut is end without forgetting the person: the browser closed, its
// profile removed, and a sign-in view stopped. The caller holds sess.mu.
func (p *Pool) shut(sess *person) {
	if sess.idle != nil {
		sess.idle.Stop()
	}
	if sess.view != nil {
		sess.view.halt()
		sess.view = nil
	}
	if sess.b != nil {
		sess.b.Close()
		sess.b = nil
	}
	if sess.profile != "" {
		removeProfile(sess.profile)
		sess.profile = ""
	}
	sess.owner = ""
	sess.mode, sess.sites, sess.blocked, sess.kept = modePlain, nil, nil, nil
}

// removeProfile removes a profile folder, trying again for a moment while
// the browser's last files are let go.
func removeProfile(dir string) {
	for i := 0; i < 20; i++ {
		if err := os.RemoveAll(dir); err == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// tenantFolder is the person's own folder, the parent of their uploads.
func tenantFolder(s *tenant.Store) (string, error) {
	if s == nil || s.Files() == nil {
		return "", errors.New("the person's folder is not known")
	}
	return filepath.Abs(filepath.Dir(s.Files().Name()))
}

// start starts the person's browser, with a fresh empty profile in their
// own folder, and proves it holds no cookies. With m modeSignedIn or
// modeView it then sets the kept cookies of the person's listed sites,
// before the first page, and proves it holds no others (P10-09).
func (p *Pool) start(ctx context.Context, s *tenant.Store, sess *person, m mode) error {
	driver := p.o.Driver
	program := ""
	if driver == nil {
		var err error
		if program, err = FindProgram(p.o.Program); err != nil {
			return err
		}
		driver = Chromium{}
	}
	folder, err := tenantFolder(s)
	if err != nil {
		return err
	}
	// The person's sites, read before the browser starts: their hosts are
	// off the block list for this person only.
	sites, err := Sites(ctx, s)
	if err != nil {
		if m == modeView {
			return err
		}
		sites = nil
	}
	blocked := guard.Unblock(p.o.Blocked, domainsOf(sites))
	profile := guard.Profile(folder)
	removeProfile(profile) // what a browser that was killed left
	if err := os.MkdirAll(profile, 0o700); err != nil {
		return fmt.Errorf("the browser's profile folder could not be made: %w", err)
	}
	entries, err := os.ReadDir(profile)
	if err != nil {
		return err
	}
	if err := guard.CheckProfile(profile, folder, len(entries)); err != nil {
		return err
	}
	var keep []string // P10-11: the sites a browsing call may not send to
	if m == modeSignedIn {
		keep = domainsOf(sites)
	}
	policy := func(ctx context.Context, address, method string, sending bool) error {
		if sess.browsing.Load() {
			return p.policyKeeping(ctx, address, method, sending, blocked, keep)
		}
		return p.policyWith(ctx, address, method, sending, blocked)
	}
	b, err := driver.Start(ctx, Launch{Program: program, Profile: profile, Width: p.o.Width, Height: p.o.Height, Window: p.o.Window, Policy: policy})
	if err != nil {
		removeProfile(profile)
		return err
	}
	cookies, err := b.Cookies(ctx)
	if err == nil {
		err = guard.CheckCookies(cookies, nil)
	}
	kept := map[string][32]byte{}
	if err == nil && m != modePlain && len(sites) > 0 {
		err = setKept(ctx, s, b, sites, kept)
	}
	if err != nil {
		b.Close()
		removeProfile(profile)
		return fmt.Errorf("the browser was closed as it started: %w", err)
	}
	if m == modeView {
		// The person drives it: their own clicks may send their sign-in.
		b.SetSending(true)
	}
	sess.b, sess.profile, sess.owner = b, profile, ""
	sess.mode, sess.sites, sess.blocked, sess.kept = m, sites, blocked, kept
	go func() {
		// A browser that stops by itself is forgotten, and the next call
		// starts a fresh one.
		<-b.Done()
		sess.mu.Lock()
		defer sess.mu.Unlock()
		if sess.b == b {
			p.end(sess)
		}
	}()
	return nil
}

// policy decides each request a browser is about to make: the guard's
// rule, then the host's addresses.
func (p *Pool) policy(ctx context.Context, address, method string, sending bool) error {
	return p.policyWith(ctx, address, method, sending, p.o.Blocked)
}

// policyWith is policy with a person's own block list (P10-09).
func (p *Pool) policyWith(ctx context.Context, address, method string, sending bool, blocked []string) error {
	return p.policyKeeping(ctx, address, method, sending, blocked, nil)
}

// policyKeeping is policyWith while a call that only browses is under way:
// nothing may be sent to the sites in keep (P10-11).
func (p *Pool) policyKeeping(ctx context.Context, address, method string, sending bool, blocked, keep []string) error {
	if err := guard.CheckRequest(guard.Request{URL: address, Method: method, Sending: sending, Keep: keep}, blocked); err != nil {
		return err
	}
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil // the browser's own, which the guard let through
	}
	return p.hostAllowed(ctx, u.Hostname())
}

func (p *Pool) hostAllowed(ctx context.Context, host string) error {
	host = strings.ToLower(strings.Trim(host, "[]"))
	if p.o.HostAllowed != nil {
		return p.o.HostAllowed(ctx, host)
	}
	p.mu.Lock()
	v, ok := p.hosts[host]
	p.mu.Unlock()
	if ok && time.Since(v.at) < hostCache {
		return v.err
	}
	err := publicHost(ctx, host)
	p.mu.Lock()
	if len(p.hosts) > 4096 {
		p.hosts = map[string]hostVerdict{}
	}
	p.hosts[host] = hostVerdict{err: err, at: time.Now()}
	p.mu.Unlock()
	return err
}

// publicHost is web_fetch's rule for a host: not a name that means this
// machine or a home network, and every address it resolves to on the
// public internet.
func publicHost(ctx context.Context, host string) error {
	if a, err := netip.ParseAddr(host); err == nil {
		if !web.IsPublic(a.Unmap()) {
			return fmt.Errorf("%s is not on the public internet, and the browser reads only public pages", host)
		}
		return nil
	}
	if web.IsLocalName(host) {
		return fmt.Errorf("%s names this machine or a home network, and the browser reads only public pages", host)
	}
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(addrs) == 0 {
		return fmt.Errorf("%s could not be found", host)
	}
	for _, a := range addrs {
		if !web.IsPublic(a.Unmap()) {
			return fmt.Errorf("%s points at an address that is not on the public internet, and the browser reads only public pages", host)
		}
	}
	return nil
}
