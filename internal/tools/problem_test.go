package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/audit"
)

// A tool whose own code knows why it failed says so beside its error
// (decision 1014): the result carries the problem for the screen, and the
// words the model reads, and the audit log keeps, are the same as without.
func TestAProblemRidesBesideTheWordsAndNeverInThem(t *testing.T) {
	s := newStore(t)
	r := New()
	gone := errors.New("the calendar connector's list_events failed: the sign-in is gone")
	fails := func(name string, err error) Tool {
		return Tool{Name: name, Description: "Fails.", InputSchema: anyObject, ReadOnly: true,
			Run: func(context.Context, Input) (string, error) { return "", err }}
	}
	want := Problem{Code: ProblemSignInGone, Connector: "Google"}
	for _, tool := range []Tool{
		fails("plain", gone),
		fails("coded", WithProblem(gone, want)),
		fails("wrapped", fmt.Errorf("%w", WithProblem(gone, want))),
	} {
		if err := r.Add(tool); err != nil {
			t.Fatal(err)
		}
	}
	run := func(name string) Result {
		return r.Run(context.Background(), Call{Store: s, RequestID: "req-" + name, Actor: "person", ID: "call_" + name, Name: name, Input: json.RawMessage(`{}`)})
	}
	plain, coded, wrapped := run("plain"), run("coded"), run("wrapped")
	if plain.Problem != (Problem{}) {
		t.Errorf("an error with no problem came to %+v", plain.Problem)
	}
	if coded.Problem != want || wrapped.Problem != want {
		t.Errorf("the problems are %+v and %+v, want %+v", coded.Problem, wrapped.Problem, want)
	}
	for _, res := range []Result{coded, wrapped} {
		if res.Status != StatusError || !res.Block.IsError || text(res.Block) != text(plain.Block) {
			t.Errorf("a problem changed the result: %q, and without it %q", text(res.Block), text(plain.Block))
		}
	}
	// The audit log keeps the result as the model reads it, and no more.
	got := entries(t, s, "req-coded")
	if len(got) != 2 || got[1].Outcome != audit.OutcomeError {
		t.Fatalf("the call left %+v", got)
	}
	var kept map[string]json.RawMessage
	if err := json.Unmarshal([]byte(got[1].Received), &kept); err != nil || len(kept) != 2 {
		t.Errorf("the audit log's entry holds %s", got[1].Received)
	}

	// Nothing but an error a tool returned carries one.
	if err := WithProblem(nil, want); err != nil {
		t.Errorf("no error became %v", err)
	}
	if err := WithProblem(gone, Problem{}); err != gone {
		t.Errorf("an empty problem changed the error to %v", err)
	}
	if _, ok := ProblemOf(gone); ok {
		t.Error("a plain error reads as having a problem")
	}
	declined := r.Decline(Call{Store: s, RequestID: "req-declined", ID: "call_d", Name: "coded", Input: json.RawMessage(`{}`)}, "No tool was run.")
	if declined.Problem != (Problem{}) {
		t.Errorf("a declined call has the problem %+v", declined.Problem)
	}
}
