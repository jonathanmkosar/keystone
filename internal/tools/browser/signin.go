package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jonathanmkosar/keystone/internal/audit"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// The sign-in view (P10-09): a person's page, not a tool. Keystone starts
// the agent's browser for that person with their kept sign-ins, opens the
// site's front page, and shows it as a screenshot the view asks for about
// twice a second. The person's own clicks, scrolls and keys go to the page
// over the devtools pipe, handed over with each poll and sent in the
// background, so a poll takes as long whatever it carries. The model is not
// in this loop: no tool opens the view, and a tool call while it is open is
// refused. What the person types is never written anywhere, not even its
// length: the audit log has one entry when the view opens and one when it
// closes, naming the cookies kept, never their values.
//
// Done keeps the listed sites' cookies, sealed, and closes the browser.
// Cancel closes it and keeps nothing of the session. With no click, scroll
// or key for agents.browser_signin_idle the view closes as Cancel.

// Audit actions of the view's two entries.
const (
	ActionSignInOpened = "browser sign-in opened"
	ActionSignInClosed = "browser sign-in closed"
)

// How a sign-in view closed.
const (
	ClosedDone   = "done"
	ClosedCancel = "cancel"
	ClosedIdle   = "idle"
)

// ErrNoView says the person has no sign-in view open.
var ErrNoView = errors.New("no sign-in view is open")

type signInView struct {
	site   Site
	events chan InputEvent
	quit   chan struct{}
	done   chan struct{}
	once   sync.Once
	idle   *time.Timer
	// last is when the person last clicked, scrolled or pressed a key.
	last time.Time
	// shot is the last poll's screenshot, and shotN its number: the page
	// asks for it by number from a route of its own, since its own content
	// policy takes images from Keystone's own address only. It is kept in
	// memory alone, until the next poll or the view's close.
	shot  []byte
	shotN int
}

func newView(site Site, b Browser) *signInView {
	v := &signInView{site: site, events: make(chan InputEvent, 4096), quit: make(chan struct{}), done: make(chan struct{}), last: time.Now()}
	go func() {
		defer close(v.done)
		for {
			select {
			case <-v.quit:
				return
			case ev := <-v.events:
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				// An event the page did not take is dropped: its error says
				// nothing the person needs, and it is written nowhere.
				_ = b.Input(ctx, ev)
				cancel()
			}
		}
	}()
	return v
}

// halt stops the view's events and waits for the one being sent, so
// nothing more reaches the page.
func (v *signInView) halt() {
	v.once.Do(func() {
		if v.idle != nil {
			v.idle.Stop()
		}
		close(v.quit)
	})
	<-v.done
	for {
		select {
		case <-v.events:
		default:
			return
		}
	}
}

// Frame is what one poll of the view answers.
type Frame struct {
	// Open says the view is open. Closed says how it closed when it is not:
	// done, cancel or idle, or empty when none was open.
	Open   bool   `json:"open"`
	Closed string `json:"closed,omitempty"`
	Site   string `json:"site,omitempty"`
	URL    string `json:"url,omitempty"`
	Title  string `json:"title,omitempty"`
	// Shot numbers the screenshot this poll took, a JPEG the page reads from
	// GET /api/v1/browser/signin/shots/{shot}. Width and Height are the
	// browser's window, the screenshot's pixels, which a click's X and Y
	// are in.
	Shot   int `json:"shot,omitempty"`
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
	// IdleMS is how long until the view closes by itself with nothing done.
	IdleMS int64 `json:"idle_ms,omitempty"`
}

// Closed is what closing the view did.
type Closed struct {
	Site string `json:"site"`
	How  string `json:"how"`
	// Kept are the names of the cookies kept, by site: never a value.
	Kept map[string][]string `json:"kept"`
}

// siteAddress is the page the view opens for a site.
func (p *Pool) siteAddress(domain string) string {
	if p.o.SiteAddress != nil {
		return p.o.SiteAddress(domain)
	}
	return "https://" + domain + "/"
}

// ViewOpen says whether the person has a sign-in view open, and for which
// site.
func (p *Pool) ViewOpen(tenantID string) (Site, bool) {
	sess := p.existing(tenantID)
	if sess == nil {
		return Site{}, false
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.view == nil {
		return Site{}, false
	}
	return sess.view.site, true
}

// OpenSignIn opens the sign-in view for one of the person's sites: the
// agent's browser is closed (its sign-ins were kept after its last call),
// and a browser of the person's own is started with the kept sign-ins and
// opens the site's front page. A view already open for the site is the
// one returned.
func (p *Pool) OpenSignIn(ctx context.Context, s *tenant.Store, siteID string) (Site, error) {
	if !p.o.Enabled(ctx, s) {
		return Site{}, errors.New(Off)
	}
	p.flush(ctx, s)
	x, err := siteByID(ctx, s, siteID)
	if err != nil {
		return Site{}, err
	}
	sess, ok := p.personOf(s.TenantID())
	if !ok {
		return Site{}, errClosedPool
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.gone {
		return p.OpenSignIn(ctx, s, siteID)
	}
	if sess.view != nil {
		if sess.view.site.ID == x.ID {
			return x, nil
		}
		return Site{}, fmt.Errorf("a sign-in view is open already, for %s: finish it first", sess.view.site.Domain)
	}
	p.shut(sess)
	if err := p.start(ctx, s, sess, modeView); err != nil {
		p.forget(sess)
		return Site{}, err
	}
	nctx, cancel := context.WithTimeout(ctx, p.o.PageTimeout)
	err = sess.b.Navigate(nctx, p.viewAddress(s.TenantID(), x)) // P10-10: where a check from the chat waits, or the front page
	cancel()
	if err != nil {
		p.end(sess)
		return Site{}, fmt.Errorf("%s could not be opened: %w", x.Domain, err)
	}
	sess.b.Notes() // what the page did as it loaded is not the model's
	v := newView(x, sess.b)
	sess.view = v
	v.idle = time.AfterFunc(p.o.SignInIdle, func() { p.viewIdle(sess, v) })
	received, _ := json.Marshal(struct {
		Site string `json:"site"`
	}{x.Domain})
	reqID := audit.RequestID(ctx)
	if reqID == "" {
		reqID = audit.NewRequestID()
	}
	audit.Append(context.WithoutCancel(ctx), s, audit.Entry{Kind: audit.KindAPI, RequestID: reqID, Actor: "person", Action: ActionSignInOpened, Outcome: audit.OutcomeOK, Received: string(received)})
	return x, nil
}

// SignInFrame hands the person's events to the page and answers with a
// screenshot. The events are sent in the background, in order.
func (p *Pool) SignInFrame(ctx context.Context, s *tenant.Store, events []InputEvent) (Frame, error) {
	p.flush(ctx, s)
	if len(events) > maxEvents {
		return Frame{}, fmt.Errorf("a poll carries at most %d events", maxEvents)
	}
	for _, ev := range events {
		if err := checkEvent(ev, p.o.Width, p.o.Height); err != nil {
			return Frame{}, err
		}
	}
	sess := p.existing(s.TenantID())
	if sess == nil {
		return Frame{Closed: p.lastClosed(s.TenantID())}, nil
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	v := sess.view
	if v == nil || sess.b == nil {
		return Frame{Closed: p.lastClosed(s.TenantID())}, nil
	}
	if len(events) > 0 {
		v.last = time.Now()
		v.idle.Reset(p.o.SignInIdle)
	}
	for _, ev := range events {
		select {
		case v.events <- ev:
		default:
			return Frame{}, errors.New("the view sent more than the page can take: wait a moment")
		}
	}
	f := Frame{Open: true, Site: v.site.Domain, Width: p.o.Width, Height: p.o.Height, IdleMS: time.Until(v.last.Add(p.o.SignInIdle)).Milliseconds()}
	sctx, cancel := context.WithTimeout(ctx, p.o.PageTimeout)
	defer cancel()
	if shot, err := sess.b.Screenshot(sctx); err == nil && len(shot) > 0 {
		v.shot = shot
		v.shotN++
	}
	f.Shot = v.shotN
	if pg, err := sess.b.Page(sctx, -1); err == nil {
		f.URL, f.Title = pg.URL, clip(pg.Title, 180)
	}
	sess.b.Notes()
	return f, nil
}

// SignInShot is the last screenshot of the person's open view, asked for
// by its number n, or the one before it (a poll may have taken a newer one
// meanwhile); ok is false otherwise.
func (p *Pool) SignInShot(tenantID string, n int) ([]byte, bool) {
	sess := p.existing(tenantID)
	if sess == nil {
		return nil, false
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.view == nil || n < sess.view.shotN-1 || n > sess.view.shotN || len(sess.view.shot) == 0 {
		return nil, false
	}
	return sess.view.shot, true
}

// CloseSignIn closes the view: with keep, Done, which keeps the listed
// sites' cookies; without, Cancel, which keeps nothing of the session.
func (p *Pool) CloseSignIn(ctx context.Context, s *tenant.Store, keep bool) (Closed, error) {
	p.flush(ctx, s)
	sess := p.existing(s.TenantID())
	if sess == nil {
		return Closed{}, ErrNoView
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.view == nil {
		return Closed{}, ErrNoView
	}
	how := ClosedCancel
	if keep {
		how = ClosedDone
	}
	got, entry, err := p.closeView(ctx, s, sess, how)
	audit.Append(context.WithoutCancel(ctx), s, entry)
	return got, err
}

// closeView closes a view and returns what it did and its audit entry. The
// caller holds sess.mu.
func (p *Pool) closeView(ctx context.Context, s *tenant.Store, sess *person, how string) (Closed, audit.Entry, error) {
	v := sess.view
	v.halt() // nothing more of the person's reaches the page
	got := Closed{Site: v.site.Domain, How: how, Kept: map[string][]string{}}
	var err error
	if how == ClosedDone && s != nil {
		var kept map[string][]string
		kept, err = p.keepSignIns(ctx, s, sess, v.site.ID)
		for site, n := range kept {
			got.Kept[site] = n
		}
		if len(got.Kept[v.site.Domain]) > 0 {
			markSignedIn(ctx, s, v.site.ID)
		}
	}
	sess.view = nil
	p.end(sess)
	p.noteClosed(sess.tenantID, how)
	received, _ := json.Marshal(got)
	reqID := audit.RequestID(ctx)
	if reqID == "" {
		reqID = audit.NewRequestID()
	}
	actor := "person"
	if how == ClosedIdle {
		actor = "keystone"
	}
	return got, audit.Entry{Kind: audit.KindAPI, RequestID: reqID, Actor: actor, Action: ActionSignInClosed, Outcome: audit.OutcomeOK, Received: string(received)}, err
}

// viewIdle closes a view that had nothing done for the idle time, as
// Cancel. Its audit entry is written at once with the install, or at the
// person's next call.
func (p *Pool) viewIdle(sess *person, v *signInView) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.view != v {
		return
	}
	_, entry, _ := p.closeView(context.Background(), nil, sess, ClosedIdle)
	if p.o.Install != nil {
		if s, err := p.o.Install.Store(sess.tenantID); err == nil {
			_, err = audit.Append(context.Background(), s, entry)
			s.Close()
			if err == nil {
				return
			}
		}
	}
	p.mu.Lock()
	p.pending[sess.tenantID] = append(p.pending[sess.tenantID], entry)
	p.mu.Unlock()
}

// flush writes the audit entries of views the idle time closed with no
// store at hand.
func (p *Pool) flush(ctx context.Context, s *tenant.Store) {
	if s == nil {
		return
	}
	p.mu.Lock()
	entries := p.pending[s.TenantID()]
	delete(p.pending, s.TenantID())
	p.mu.Unlock()
	for _, e := range entries {
		audit.Append(context.WithoutCancel(ctx), s, e)
	}
}

// noteClosed and lastClosed remember how a person's last view closed, so
// the view's next poll can say.
func (p *Pool) noteClosed(tenantID, how string) {
	p.mu.Lock()
	if p.closedHow == nil {
		p.closedHow = map[string]string{}
	}
	p.closedHow[tenantID] = how
	p.mu.Unlock()
}

func (p *Pool) lastClosed(tenantID string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closedHow[tenantID]
}

// closePerson closes the person's browser, and a sign-in view, before do
// runs, and keeps it closed while it does: Forget removes a site with no
// browser that could keep its cookies again.
func (p *Pool) closePerson(tenantID string, do func() error) error {
	sess, ok := p.personOf(tenantID)
	if !ok {
		return do()
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.view != nil {
		_, entry, _ := p.closeView(context.Background(), nil, sess, ClosedCancel)
		p.mu.Lock()
		p.pending[tenantID] = append(p.pending[tenantID], entry)
		p.mu.Unlock()
	}
	p.end(sess)
	return do()
}
