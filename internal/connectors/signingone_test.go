package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/chat"
	"github.com/jonathanmkosar/keystone/internal/google"
	"github.com/jonathanmkosar/keystone/internal/google/googletest"
	"github.com/jonathanmkosar/keystone/internal/mcp"
	"github.com/jonathanmkosar/keystone/internal/mcp/mcptest"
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

// A Google tool whose sign-in is refused says so beside its error
// (decision 1014): the problem names Google, for Gmail and Calendar alike,
// and the words the model reads are the ones it read before. A call that
// fails for another reason carries none.
func TestAGoogleToolSaysItsSignInIsRefusedBesideItsWords(t *testing.T) {
	stand := googletest.New()
	o := googleOptions(t, stand)
	g := signedIn(t, stand, o)
	pool := NewPool(o, t.Logf)
	defer pool.Close()
	want := tools.Problem{Code: tools.ProblemSignInGone, Connector: "Google"}
	g.with(g.one, func(s *tenant.Store) {
		made, _ := chat.Create(s)
		_, run := pool.ForCall(bg(), s, made.ID, nil, nil)
		call := func(name, args string) error {
			_, err := run[name].Run(bg(), tools.Input{Store: s, Args: json.RawMessage(args)})
			return err
		}
		// Google has no such message: the tool's own failure, not the sign-in's.
		err := call("gmail_read", `{"id":"nosuchmessage"}`)
		if _, has := tools.ProblemOf(err); err == nil || has {
			t.Errorf("a message that is not there gave %v, with a problem: %v", err, has)
		}

		refresh, _, _ := s.Secrets().Get(GoogleSecret)
		o.Google.tokens.drop(s.TenantID() + "/" + GoogleSecret)
		if err := google.Revoke(context.Background(), o.googleHTTP(), o.Google.Endpoints, refresh); err != nil {
			t.Fatal(err)
		}
		for name, said := range map[string]string{
			"gmail_search":         "the Gmail connector's search failed: " + google.ErrSignInGone.Error(),
			"calendar_list_events": "the Google Calendar connector's list_events failed: " + google.ErrSignInGone.Error(),
		} {
			err := call(name, `{}`)
			if err == nil || err.Error() != said {
				t.Errorf("%s with a revoked sign-in says %v, want %q", name, err, said)
			}
			if p, _ := tools.ProblemOf(err); p != want {
				t.Errorf("%s with a revoked sign-in has the problem %+v, want %+v", name, p, want)
			}
		}

		// No sign-in stored at all is one too.
		if err := s.Secrets().Delete(GoogleSecret); err != nil {
			t.Fatal(err)
		}
		err = call("gmail_search", `{}`)
		if p, _ := tools.ProblemOf(err); err == nil || !strings.Contains(err.Error(), errNoGoogle.Error()) || p != want {
			t.Errorf("no sign-in stored gave %v with the problem %+v", err, p)
		}
	})
}


// Which errors say why a connector's call failed. Google answering 401 is
// a refused sign-in, and any other answer of Google's is nothing, whatever
// its words. A remote connector's is told by the kind of its error alone,
// so nothing a server writes back can make one.
func TestWhichErrorsSayWhyAConnectorsCallFailed(t *testing.T) {
	gmail := Connector{Name: "gmail", Label: "Gmail", Transport: TransportGoogle, Secret: GoogleSecret}
	notes := Connector{Name: "notes", Label: "Notes", Transport: TransportHTTP}
	said := errors.New("what the model reads")
	gone, unreached := tools.ProblemSignInGone, tools.ProblemUnreachable
	for _, c := range []struct {
		what      string
		c         Connector
		cause     error
		code, who string
	}{
		{"Google's 401", gmail, &google.Error{Status: 401}, gone, "Google"},
		{"Google's 403", gmail, &google.Error{Status: 403, Reason: google.ErrSignInGone.Error()}, "", ""},
		{"Google's 404", gmail, &google.Error{Status: 404}, "", ""},
		{"a refresh Google no longer takes, as words", gmail, errors.New(google.ErrSignInGone.Error()), gone, "Google"},
		{"no Google sign-in stored", gmail, errNoGoogle, gone, "Google"},
		{"Google not reached", gmail, google.ErrUnreachable, unreached, "Google"},
		{"Google's sign-in not reached, as words", gmail, errors.New("Keystone could not reach Google's sign-in: try again later"), unreached, "Google"},
		{"a remote server that refused the token", notes, fmt.Errorf("%w (HTTP status 401)", mcp.ErrRefused), gone, "Notes"},
		{"a remote server's own words", notes, errors.New(mcp.ErrRefused.Error()), "", ""},
		{"a remote server not reached", notes, fmt.Errorf("%w: connection refused", mcp.ErrUnreachable), unreached, "Notes"},
		{"a remote server's words of not being reached", notes, errors.New(mcp.ErrUnreachable.Error()), "", ""},
	} {
		err := callProblem(c.c, c.cause, said)
		if err == nil || err.Error() != said.Error() {
			t.Errorf("%s: the words became %v", c.what, err)
		}
		p, has := tools.ProblemOf(err)
		if has != (c.code != "") || p.Code != c.code || p.Connector != c.who {
			t.Errorf("%s: the problem is %+v (%v), want %q for %q", c.what, p, has, c.code, c.who)
		}
	}
}

// A remote connector whose server refuses the token it is sent says so
// beside its error, by the name the person gave it, and one whose server
// is down says that; a tool of its that fails by its own account does not.
func TestARemoteToolSaysItsTokenIsRefusedOrItsServerIsDown(t *testing.T) {
	s, _ := stores(t)
	notes := mcptest.Notes()
	srv := notesHTTP(t, s, notes)
	p := NewPool(options(t), t.Logf)
	defer p.Close()
	c, _ := chat.Create(s)
	_, run := p.ForCall(bg(), s, c.ID, nil, nil)

	_, err := run["notes_fail"].Run(bg(), tools.Input{Store: s, Args: json.RawMessage(`{}`)})
	if _, has := tools.ProblemOf(err); err == nil || has {
		t.Errorf("a tool that failed by its own account gave %v, with a problem: %v", err, has)
	}

	notes.Token = "another-invented-token" // the server no longer takes the one that is stored
	_, err = run["notes_search"].Run(bg(), tools.Input{Store: s, Args: json.RawMessage(`{"query":"tide"}`)})
	if err == nil || !strings.Contains(err.Error(), "the Notes connector could not take the call: "+mcp.ErrRefused.Error()) {
		t.Fatalf("a refused token gave %v", err)
	}
	if got, _ := tools.ProblemOf(err); got != (tools.Problem{Code: tools.ProblemSignInGone, Connector: "Notes"}) {
		t.Errorf("a refused token has the problem %+v", got)
	}

	srv.Close() // the server is gone
	_, err = run["notes_search"].Run(bg(), tools.Input{Store: s, Args: json.RawMessage(`{"query":"tide"}`)})
	if got, _ := tools.ProblemOf(err); err == nil || got != (tools.Problem{Code: tools.ProblemUnreachable, Connector: "Notes"}) {
		t.Errorf("a server that is down gave %v with the problem %+v", err, got)
	}
}
