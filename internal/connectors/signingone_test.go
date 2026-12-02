package connectors

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/chat"
	"github.com/jonathanmkosar/keystone/internal/google"
	"github.com/jonathanmkosar/keystone/internal/google/googletest"
	"github.com/jonathanmkosar/keystone/internal/mcp"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tools"
)

// A Google tool call that finds the sign-in gone keeps it on that
// connector (P10-21), so the new chat screen can offer Reconnect; the
// connector that was not called is as it was, and a sign-in that works
// again clears it.
func TestAToolCallKeepsThatTheSignInIsGone(t *testing.T) {
	stand := googletest.New()
	o := googleOptions(t, stand)
	g := signedIn(t, stand, o)
	pool := NewPool(o, t.Logf)
	defer pool.Close()
	g.with(g.one, func(s *tenant.Store) {
		made, _ := chat.Create(s)
		_, run := pool.ForCall(bg(), s, made.ID, nil, nil)
		gone := func(name string) bool {
			k, err := Get(bg(), s, name)
			if err != nil {
				t.Fatal(err)
			}
			if !IsGoogle(k.Connector) {
				t.Errorf("%s is not seen as one of Google's", name)
			}
			return SignInGone(k)
		}
		if _, err := run["gmail_search"].Run(bg(), tools.Input{Store: s, Args: json.RawMessage(`{"query":"tide"}`)}); err != nil {
			t.Fatal(err)
		}
		if gone("gmail") {
			t.Error("a sign-in that works is kept as gone")
		}

		refresh, _, _ := s.Secrets().Get(GoogleSecret)
		o.Google.tokens.drop(s.TenantID() + "/" + GoogleSecret)
		if err := google.Revoke(context.Background(), o.googleHTTP(), o.Google.Endpoints, refresh); err != nil {
			t.Fatal(err)
		}
		if _, err := run["gmail_search"].Run(bg(), tools.Input{Store: s, Args: json.RawMessage(`{}`)}); err == nil {
			t.Fatal("a revoked sign-in ran the tool")
		}
		if !gone("gmail") {
			t.Error("the call that found the sign-in gone did not keep it")
		}
		if gone("calendar") {
			t.Error("the connector that was not called is kept as gone")
		}

		// Off, it is asked for nothing, so it needs nothing.
		if err := SetEnabled(bg(), s, "gmail", false); err != nil {
			t.Fatal(err)
		}
		if gone("gmail") {
			t.Error("a connector that is off is kept as needing its sign-in")
		}
		if err := SetEnabled(bg(), s, "gmail", true); err != nil {
			t.Fatal(err)
		}
		// Its tools kept again, as a new sign-in does, clears it.
		k, _ := Get(bg(), s, "gmail")
		if err := saveGoogleTools(bg(), s, k.Connector, o.MaxTools); err != nil {
			t.Fatal(err)
		}
		if gone("gmail") {
			t.Error("a sign-in that was made again is still kept as gone")
		}
	})
}

// A remote connector whose server refused its token is one too; any other
// problem is not.
func TestSignInGoneReadsTheKeptProblem(t *testing.T) {
	on := Connector{Name: "notes", Transport: TransportHTTP, Enabled: true}
	for problem, want := range map[string]bool{
		"": false,
		"the server could not be reached: dial tcp: connection refused": false,
		mcp.ErrRefused.Error() + " (HTTP status 401)":                   true,
		errNoGoogle.Error():          true,
		google.ErrSignInGone.Error(): true,
	} {
		if got := SignInGone(Kept{Connector: on, Problem: problem}); got != want {
			t.Errorf("the problem %q reads as a sign-in gone: %v", problem, got)
		}
	}
	if IsGoogle(on) {
		t.Error("a remote connector is seen as one of Google's")
	}
}
