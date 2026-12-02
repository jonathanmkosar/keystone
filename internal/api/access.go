package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jonathanmkosar/keystone/internal/access"
	"github.com/jonathanmkosar/keystone/internal/audit"
	"github.com/jonathanmkosar/keystone/internal/signin"
)

// Sign-in through Cloudflare Access (P2-06). A person who has passed
// Access carries its signed token, and this door turns a token Keystone
// has verified itself into an ordinary session, with no sign-in card.
// docs/architecture/access.md has the whole of it.

// The states of an AccessReply.
const (
	// AccessSignedIn: the token was verified, its email is one person's,
	// and that person now has a session.
	AccessSignedIn = "signed_in"
	// AccessNone: nothing was tried, because sign-in through Access is off
	// or the request carries no token. The sign-in card is shown as ever.
	AccessNone = "none"
	// AccessNoAccount: the token was verified and its email belongs to
	// nobody here. No session, and no sign-in card either.
	AccessNoAccount = "no_account"
)

// AccessReply answers POST /api/v1/session/access.
type AccessReply struct {
	// State is signed_in, none or no_account.
	State string `json:"state"`
	// Person and Session are there when State is signed_in.
	Person  *Person      `json:"person,omitempty"`
	Session *SessionInfo `json:"session,omitempty"`
	// Email is the verified address, when State is no_account, so the page
	// can say which address has no account.
	Email string `json:"email,omitempty"`
	// SignOut is the path that ends Cloudflare's own session, when State is
	// no_account and the install has one, so the person can come back with
	// another address.
	SignOut string `json:"sign_out,omitempty"`
}

const accessSignInAction = "POST " + Prefix + "session/access"

// accessRoute is the door. Like the password's, it is not inside
// audit.Wrap, because the call has no session yet: it writes its own entry
// in the audit log of the person the token was for, under its own action,
// which is how this sign-in is told from a password's. A token that is
// refused, and an email that is nobody's, have no person's log to go in
// and are noted in the server's log.
func accessRoute(s Shell, name func(id string) string, info func(signin.Session) SessionInfo) Route {
	logf := s.Log.Printf
	open := func(w http.ResponseWriter, r *http.Request) {
		id := audit.RequestID(r.Context())
		proof := ""
		if s.Access != nil {
			proof = access.TokenOf(r)
		}
		if proof == "" {
			WriteJSON(w, http.StatusOK, AccessReply{State: AccessNone})
			return
		}
		start := time.Now()
		who, err := s.Access.Verify(r.Context(), proof)
		switch {
		case errors.Is(err, access.ErrKeys):
			logf("%s sign-in through Cloudflare Access could not be checked: %v", id, err)
			Error(w, r, http.StatusServiceUnavailable, "access_unavailable", "Cloudflare Access could not be checked just now")
			return
		case err != nil:
			logf("%s sign-in through Cloudflare Access refused: %v", id, err)
			Error(w, r, http.StatusUnauthorized, "access_refused", "sign-in refused")
			return
		}
		person, found, err := s.Install.ByEmail(who.Email)
		if err != nil {
			logf("%s sign-in through Cloudflare Access failed: %v", id, err)
			Error(w, r, http.StatusInternalServerError, "failed", "sign-in failed")
			return
		}
		if !found {
			logf("%s sign-in through Cloudflare Access: %s has no account here", id, maskEmail(who.Email))
			WriteJSON(w, http.StatusOK, AccessReply{State: AccessNoAccount, Email: who.Email, SignOut: s.Access.Options().SignOutPath})
			return
		}
		store, err := s.Install.Store(person.ID)
		if err != nil {
			logf("%s sign-in through Cloudflare Access failed for tenant %s: %v", id, person.ID, err)
			Error(w, r, http.StatusInternalServerError, "failed", "sign-in failed")
			return
		}
		defer store.Close()
		record := func(status int) error {
			outcome := audit.OutcomeOK
			if status >= 500 {
				outcome = audit.OutcomeError
			} else if status >= 400 {
				outcome = audit.OutcomeRefused
			}
			_, err := audit.Append(context.WithoutCancel(r.Context()), store, audit.Entry{
				Kind: audit.KindAPI, RequestID: id, Actor: ActorPerson, Action: accessSignInAction,
				Outcome: outcome, Status: status, DurationMS: time.Since(start).Milliseconds(),
			}, proof)
			return err
		}
		token, sess, err := signin.SignInVerified(store, signin.MethodAccess, who.Expires, s.SignIn)
		switch {
		case errors.Is(err, signin.ErrDisabled):
			record(http.StatusForbidden)
			logf("%s sign-in through Cloudflare Access refused for tenant %s: disabled", id, store.TenantID())
			Error(w, r, http.StatusForbidden, "disabled", "This account is disabled. Ask the admin to enable it.")
		case errors.Is(err, signin.ErrRefused):
			record(http.StatusUnauthorized)
			logf("%s sign-in through Cloudflare Access refused for tenant %s: the token ended", id, store.TenantID())
			Error(w, r, http.StatusUnauthorized, "access_refused", "sign-in refused")
		case err != nil:
			record(http.StatusInternalServerError)
			logf("%s sign-in through Cloudflare Access failed for tenant %s: %v", id, store.TenantID(), err)
			Error(w, r, http.StatusInternalServerError, "failed", "sign-in failed")
		default:
			// A sign-in that cannot be recorded does not stand.
			if err := record(http.StatusOK); err != nil {
				signin.SignOut(store, token)
				logf("%s sign-in through Cloudflare Access for tenant %s could not be recorded: %v", id, store.TenantID(), err)
				Error(w, r, http.StatusInternalServerError, "not_recorded", "the call could not be recorded, so it was not run")
				return
			}
			SetSessionCookie(w, r, token, sess.Expires, s.SecureCookie)
			p, i := Person{ID: sess.TenantID, Name: name(sess.TenantID)}, info(sess)
			WriteJSON(w, http.StatusOK, AccessReply{State: AccessSignedIn, Person: &p, Session: &i})
		}
	}
	return Route{
		Method: "POST", Path: Prefix + "session/access", Door: true, Open: open,
		Summary: "Sign in with the token Cloudflare Access put on the request, once Keystone has verified it: no body, no password. Answers none when Access is off or the request carries no token, and no_account when the verified email is nobody's.",
		Reply:   AccessReply{},
	}
}

// leaveTo is where the page goes after signing out: the path that ends
// Cloudflare's session too, when the request came through Access. Without
// it the next page would sign the person straight back in.
func leaveTo(s Shell, r *http.Request) string {
	if s.Access == nil || access.TokenOf(r) == "" {
		return ""
	}
	return s.Access.Options().SignOutPath
}

// maskEmail is an address as the server's log keeps it: enough to know
// whose it is, and not the whole of it.
func maskEmail(email string) string {
	at := strings.LastIndexByte(email, '@')
	if at < 1 {
		return "an address"
	}
	return email[:1] + "…" + email[at:]
}
