package signin

import (
	"errors"
	"time"

	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// MethodAccess says a session was opened by a Cloudflare Access token
// that Keystone verified itself (P2-06), and not by a password or a
// passkey.
const MethodAccess = "cloudflare-access"

// SignInVerified opens a session for a person whose proof was checked
// somewhere else: internal/access verified a Cloudflare Access token, and
// the install found this one person by the email it carries. method says
// which proof it was. No password is looked at, and the count of wrong
// passwords is left as it is.
//
// The session ends at the earlier of Options.SessionLifetime from now and
// until, the end of the proof itself, so it never outlasts the token that
// bought it (decision 1001). A proof that has already ended is ErrRefused.
// A person the admin has disabled is ErrDisabled, as at every sign-in.
func SignInVerified(s *tenant.Store, method string, until time.Time, o Options) (string, Session, error) {
	if err := checkOptions(o); err != nil {
		return "", Session{}, err
	}
	if method != MethodAccess {
		return "", Session{}, errors.New("signin: " + method + " is not a proof checked outside this package")
	}
	t := now().Truncate(time.Second) // whole seconds, as a session keeps them, so it ends exactly with the proof
	if !t.Before(until) {
		return "", Session{}, ErrRefused
	}
	if left := until.Sub(t); left < o.SessionLifetime {
		o.SessionLifetime = left
	}
	return newSession(s, method, o, t)
}
