package connectors

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jonathanmkosar/keystone/internal/google"
	"github.com/jonathanmkosar/keystone/internal/mcp"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tools"
)

// A tool call that failed because its connector's sign-in is refused, or
// because its server or Google could not be reached, says so beside its
// error (decision 1014), so the chat screen can write why next to the
// step and offer Reconnect under the reply. The words the model reads are
// not touched: said is returned as it is, carrying the problem
// (tools.WithProblem).
//
// Each adapter decides it from the error its own call gave, never from
// what a server wrote back: a remote connector's from the kind of the
// error (mcp.ErrRefused, mcp.ErrUnreachable), and Google's from this
// package's and internal/google's own errors.

// googleSignInRefused reports whether a Google call failed because the
// sign-in is refused: no sign-in is stored, Google no longer takes the
// refresh token, or Google answered the access token with 401. The
// refresh's error reaches a tool as words, with any token taken out, so
// it is told by them, as noteSignInGone tells it.
func googleSignInRefused(err error) bool {
	if err == nil {
		return false
	}
	var answered *google.Error
	if errors.As(err, &answered) {
		return answered.Status == http.StatusUnauthorized
	}
	return errors.Is(err, errNoGoogle) || errors.Is(err, google.ErrSignInGone) || strings.Contains(err.Error(), google.ErrSignInGone.Error())
}

// googleUnreached reports whether a Google call had no answer at all,
// from Google's API or from its sign-in. The refresh's error reaches a
// tool as words, so it is told by Keystone's own sentence's start, which
// both errors share.
func googleUnreached(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, google.ErrUnreachable) || strings.HasPrefix(err.Error(), "Keystone could not reach Google")
}

// callProblem returns said, the error a connector's tool gives the model,
// carrying why when cause, the error its call gave, is a refused sign-in
// or a server that could not be reached. Gmail and Calendar share one
// sign-in, so theirs is named Google, as the new chat screen's Reconnect
// names it.
func callProblem(c Connector, cause, said error) error {
	name, code := c.DisplayName(), ""
	if IsGoogle(c) {
		name = "Google"
		switch {
		case googleSignInRefused(cause):
			code = tools.ProblemSignInGone
		case googleUnreached(cause):
			code = tools.ProblemUnreachable
		}
	} else {
		switch {
		case errors.Is(cause, mcp.ErrRefused):
			code = tools.ProblemSignInGone
		case errors.Is(cause, mcp.ErrUnreachable):
			code = tools.ProblemUnreachable
		}
	}
	if code == "" {
		return said
	}
	return tools.WithProblem(said, tools.Problem{Code: code, Connector: name})
}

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
