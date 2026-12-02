package connectors

import (
	"context"
	"strings"

	"github.com/jonathanmkosar/keystone/internal/google"
	"github.com/jonathanmkosar/keystone/internal/mcp"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// A sign-in that is gone (P10-21): the new chat screen's suggestions offer
// "Reconnect" for a connector whose sign-in no longer works, so the person
// learns of it where they start and not from a run that came back empty.
//
// What is known is the connector's kept problem, the words of its last
// failed try. They are compared with this package's own errors for a
// sign-in that is gone, by their text as it is written here, so a change
// of wording changes both.

// signInGoneWords are the errors that say a sign-in no longer works: a
// Google refresh token Google no longer takes, a Google connector with no
// sign-in stored, and a server that refused the token it was sent.
func signInGoneWords() []string {
	return []string{google.ErrSignInGone.Error(), errNoGoogle.Error(), mcp.ErrRefused.Error()}
}

// SignInGone reports whether a connector that is on last failed because
// its sign-in is gone: the person signs in again, or gives a new token, on
// Settings, Connectors. A connector that is off is never one: it is not
// asked for anything.
func SignInGone(k Kept) bool {
	if !k.Enabled || k.Problem == "" {
		return false
	}
	for _, words := range signInGoneWords() {
		if strings.Contains(k.Problem, words) {
			return true
		}
	}
	return false
}

// IsGoogle reports whether a connector is one of Google's, Gmail or
// Calendar, which share one sign-in.
func IsGoogle(c Connector) bool {
	_, ok := googleService(c)
	return ok
}

// noteSignInGone keeps a Google connector's problem when a tool call found
// its sign-in gone, as Check on Settings does. Any other error is the
// call's own and is not kept. The next sign-in, or a check that passes,
// clears it (SaveTools).
func (p *Pool) noteSignInGone(ctx context.Context, s *tenant.Store, c Connector, err error) {
	if err == nil || !strings.Contains(err.Error(), google.ErrSignInGone.Error()) {
		return
	}
	// The call's context may be ending with its turn; the note is one row.
	if serr := SaveTools(context.WithoutCancel(ctx), s, c.Name, nil, google.ErrSignInGone.Error(), p.o.MaxTools); serr != nil {
		p.logf("connectors: tenant %s: keeping that %s's sign-in is gone: %v", s.TenantID(), c.Name, serr)
	}
}
