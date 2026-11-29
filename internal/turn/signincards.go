package turn

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tools/browser"
)

// Signing in from the chat (P10-10): the turn's side of browser_sign_in's
// cards. The tool asks through the Asker this file puts on each call's
// context; the card is a signin_request event on the turn's stream; the
// person's page answers at POST .../signin (signinroutes.go), and the
// answer is handed to the waiting call in memory. As with get_location's
// request (P10-08), a turn no page reads cannot ask, and a request ends with
// its wait. An event never holds a user name, a password or a code: only
// the card, the site and the status. docs/architecture/browser-use.md,
// "Signing in from the chat".

// EventSignInRequest is the stream event of a sign-in card. It is sent
// pending, and again when it is answered or its wait ends.
const EventSignInRequest = "signin_request"

// The statuses of a sign-in card.
const (
	SignInPending  = "pending"   // the card waits for the person
	SignInAnswered = "answered"  // the person answered: Sign in, the code, or Done
	SignInNotNow   = "not_now"   // the person chose Not now
	SignInTimedOut = "timed_out" // nobody answered within agents.browser_signin_wait
	SignInStopped  = "stopped"   // the turn was stopped while it waited
)

// SignInRequest is a signin_request event's data, and what the answer route
// replies with. It holds no user name, password or code.
type SignInRequest struct {
	// ID names the card in the answer route.
	ID     string `json:"id"`
	TurnID string `json:"turn_id"`
	ChatID string `json:"chat_id"`
	// CallID is the browser_sign_in call that asks.
	CallID string `json:"call_id"`
	// Card is sign_in (the user name and the password), code (a one-time
	// code) or check (the sign-in view, for a check Keystone does not do).
	Card string `json:"card"`
	// Site is the site's main domain, and SiteID its id in Signed-in sites,
	// which the check card opens the sign-in view for.
	Site   string `json:"site"`
	SiteID string `json:"site_id,omitempty"`
	// Refused says the site refused what the card gave before: the card is
	// shown again, a sign-in card with the user name filled
	// (GET .../signin/{request}).
	Refused bool `json:"refused,omitempty"`
	// TimeoutMS is how long the card waits, in milliseconds:
	// agents.browser_signin_wait.
	TimeoutMS int64 `json:"timeout_ms"`
	// Status is pending, then answered, not_now, timed_out or stopped.
	Status string    `json:"status"`
	Asked  time.Time `json:"asked"`
}

// The signin_request event joins the stream's documented events.
func init() {
	streamEvents = append(streamEvents, api.EventDoc{
		Name:        EventSignInRequest,
		Description: "browser_sign_in asks the person with a card in the chat (status pending), or is done asking (answered, not_now, timed_out or stopped): sign_in for the user name and the password, code for a one-time code, check for the sign-in view. It replaces an earlier signin_request event with the same id. The page answers with POST .../signin. It never holds a user name, a password or a code (P10-10).",
		Data:        SignInRequest{},
	})
}

// signInWait is one card that waits, in memory only.
type signInWait struct {
	req SignInRequest
	// username fills a refused sign-in card, for the person's own page.
	username string
	answers  chan browser.Answer
}

// signInWaits are the cards that wait, by tenant, turn and card id.
var signInWaits sync.Map // string → *signInWait

func signInKey(tenantID, turnID, id string) string { return tenantID + "/" + turnID + "/" + id }

// signInAsker is a call's Asker: the turn it runs in and its call.
type signInAsker struct {
	r      *Runner
	t      row
	s      *tenant.Store
	callID string
}

// withSignInCards gives a tool call's context the Asker of the turn it runs
// in, so browser_sign_in can ask the page that follows the turn.
func (r *Runner) withSignInCards(ctx context.Context, s *tenant.Store, t row, callID string) context.Context {
	return browser.WithAsker(ctx, signInAsker{r: r, t: t, s: s, callID: callID})
}

func (a signInAsker) CanAsk() bool { return a.r.readers(a.s.TenantID()+"/"+a.t.ID) > 0 }

// Ask sends the card and waits for the person's answer, for wait at most,
// and no longer than the call may run.
func (a signInAsker) Ask(ctx context.Context, q browser.Ask, wait time.Duration) (browser.Answer, error) {
	r, t, s := a.r, a.t, a.s
	key := s.TenantID() + "/" + t.ID
	if r.readers(key) == 0 {
		return browser.Answer{}, errors.New("no page of the person's has this chat open")
	}
	id, err := newID()
	if err != nil {
		return browser.Answer{}, err
	}
	if dl, ok := ctx.Deadline(); ok && (wait <= 0 || time.Until(dl)-waitMargin < wait) {
		wait = max(time.Until(dl)-waitMargin, time.Millisecond)
	}
	req := SignInRequest{ID: id, TurnID: t.ID, ChatID: t.ChatID, CallID: a.callID, Card: q.Card, Site: q.Site, SiteID: q.SiteID, Refused: q.Refused,
		TimeoutMS: wait.Milliseconds(), Status: SignInPending, Asked: time.Now().UTC()}
	w := &signInWait{req: req, answers: make(chan browser.Answer, 1)}
	if q.Card == browser.CardSignIn && q.Refused {
		w.username = q.Username
	}
	k := signInKey(s.TenantID(), t.ID, id)
	signInWaits.Store(k, w)
	defer signInWaits.Delete(k)
	say := func(req SignInRequest) {
		if err := emitOne(s, t.ID, EventSignInRequest, req); err != nil && !errors.Is(err, errNoTurn) {
			r.logf("turns: %s turn %s: writing a sign-in card: %v", t.requestID, t.ID, err)
		}
		r.wake(key)
	}
	say(req)

	timer := time.NewTimer(wait)
	defer timer.Stop()
	var ans browser.Answer
	got := false
	select {
	case ans = <-w.answers:
		got = true
	case <-timer.C:
	case <-ctx.Done():
	}
	if !got {
		// An answer that came as the wait ended is still taken.
		signInWaits.Delete(k)
		select {
		case ans = <-w.answers:
			got = true
		default:
		}
	}
	switch {
	case got && ans.NotNow:
		req.Status = SignInNotNow
	case got:
		req.Status = SignInAnswered
	case ctx.Err() != nil:
		req.Status, ans.Stopped = SignInStopped, true
	default:
		req.Status, ans.TimedOut = SignInTimedOut, true
	}
	say(req)
	return ans, nil
}

// deliverSignIn hands the person's answer to the card that waits for it. It
// reports false when none of that id waits.
func deliverSignIn(k string, ans browser.Answer) (SignInRequest, bool) {
	v, ok := signInWaits.LoadAndDelete(k)
	if !ok {
		return SignInRequest{}, false
	}
	w := v.(*signInWait)
	w.answers <- ans // it holds one, and only this call sends on it
	return w.req, true
}

// waitingSignIn is the card of that id that waits, if one does.
func waitingSignIn(k string) (*signInWait, bool) {
	v, ok := signInWaits.Load(k)
	if !ok {
		return nil, false
	}
	return v.(*signInWait), true
}

// signInAskCard says on the approval card of a browser_sign_in call that
// asks because its site is set to Ask first, why it asks. A card that
// cannot be changed keeps the words it was asked with.
func (r *Runner) signInAskCard(ctx context.Context, s *tenant.Store, t row, a approvalRow, c seam.Block) approvalRow {
	site, asks := browser.SignInAsks(ctx, s, c.Name, inputOf(c.Input))
	if !asks {
		return a
	}
	why := browser.SignInAskWhy(site)
	if _, err := s.DB().Exec("UPDATE tool_approvals SET why = ? WHERE id = ?", why, a.ID); err != nil {
		r.logf("turns: %s turn %s: naming the site set to ask first on the card of %s: %v", t.requestID, t.ID, c.Name, err)
		return a
	}
	a.Why = why
	return a
}
