package browser

import (
	"context"
	"time"
)

// The cards a sign-in asks the person with, in the chat (P10-10). The tool
// asks through an Asker the turn puts on its call's context; the turn shows
// the card as a stream event, takes the person's answer at a route of its
// own, and hands it over in memory. A call with no Asker, or one whose
// Asker has no page to ask (a schedule, a background task, a sub-agent),
// never waits: it signs in with a saved password, or ends.

// The cards.
const (
	// CardSignIn asks for the user name and the password, with Remember for
	// the agent.
	CardSignIn = "sign_in"
	// CardCode asks for a one-time code the site sent the person.
	CardCode = "code"
	// CardCheck opens the sign-in view for a check Keystone does not do: a
	// bot check, a passkey, a page it cannot read.
	CardCheck = "check"
)

// Ask is one card.
type Ask struct {
	Card string
	// Site is the main domain, and SiteID its id in Signed-in sites, for
	// the check card's sign-in view.
	Site   string
	SiteID string
	// Refused says the site refused the password (or the user name, or the
	// code) the card asked for before.
	Refused bool
	// Username is the user name a refused card is filled with. It is held
	// in memory only, for the person's own page, and is never put in an
	// event.
	Username string
}

// Answer is the person's answer to one card. A user name, a password and a
// code are held in memory only, for the call that asked.
type Answer struct {
	Username string
	Password string
	// Remember says the person saved the sign-in in their vault (the card's
	// route saved it).
	Remember bool
	Code     string
	// Done says the person finished the check in the sign-in view, or did
	// what the site asked of them elsewhere.
	Done bool
	// NotNow, TimedOut and Stopped end the sign-in: the person chose not
	// to, nobody answered within agents.browser_signin_wait, or the turn
	// was stopped.
	NotNow   bool
	TimedOut bool
	Stopped  bool
}

// Asker shows the person a card and waits for the answer.
type Asker interface {
	// CanAsk says a page of the person's follows the turn now, so a card
	// can be answered.
	CanAsk() bool
	// Ask shows the card and waits for the answer, for wait at most.
	Ask(ctx context.Context, a Ask, wait time.Duration) (Answer, error)
}

type askerKey struct{}

// WithAsker gives a tool call's context the Asker of the turn it runs in.
func WithAsker(ctx context.Context, a Asker) context.Context {
	return context.WithValue(ctx, askerKey{}, a)
}

// askerOf is the call's Asker, or nil when it has none.
func askerOf(ctx context.Context) Asker {
	a, _ := ctx.Value(askerKey{}).(Asker)
	return a
}
