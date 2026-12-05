package api

import (
	"context"
	"net/http"
)

// A request that arrived on the second address (server.also_address,
// decision 1020) came over plain HTTP from the home network, with no
// Cloudflare sign-in in front. The server marks it, and the API holds it to
// less (decision 1021): no admin routes, no setting of a password with a
// setup code, and a session cookie without the HTTPS-only mark, which that
// address could not send back.

type localNetworkKey struct{}

// WithLocalNetwork marks a request's context as having arrived on the
// second address.
func WithLocalNetwork(ctx context.Context) context.Context {
	return context.WithValue(ctx, localNetworkKey{}, true)
}

// OnLocalNetwork reports whether the request arrived on the second address.
func OnLocalNetwork(r *http.Request) bool {
	on, _ := r.Context().Value(localNetworkKey{}).(bool)
	return on
}

// LocalNetwork wraps a handler for the second address: every request it
// serves is marked.
func LocalNetwork(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(WithLocalNetwork(r.Context())))
	})
}

// refusedOnLocalNetwork are the paths the second address does not serve:
// the admin's, and the one that sets a password with a setup code. An admin
// session can make a setup code for any person, so both stay on this
// machine and behind the tunnel.
func refusedOnLocalNetwork(path string) bool {
	return IsAdminPath(path) || path == Prefix+"setup"
}

// cookieSecure says whether a cookie gets the HTTPS-only mark: when the
// setting or the request's own TLS says so, and never on the second
// address, whose browser would not send it back over plain HTTP.
func cookieSecure(r *http.Request, secure bool) bool {
	return (secure || r.TLS != nil) && !OnLocalNetwork(r)
}
