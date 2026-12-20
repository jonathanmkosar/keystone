package tools

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"

	"keystone/internal/audit"
	"keystone/internal/tools/approval"
)

// A tool withheld from the person is refused before anything else is
// asked: a tool that only reads does not run, and neither does a tool that
// changes something with the person's own approval of that very call. The
// model reads the caller's words, and the audit log has the call, refused
// (P15-04).
func TestAWithheldToolIsRefusedWhateverItIs(t *testing.T) {
	s := newStore(t)
	var ran atomic.Int32
	r := New()
	for _, tool := range []Tool{echo("reads", true, &ran), echo("changes", false, &ran)} {
		if err := r.Add(tool); err != nil {
			t.Fatal(err)
		}
	}
	const why = "The tool was not run. It is withheld, for a test."
	input := json.RawMessage(`{"note":"an invented note"}`)
	grant := approval.Answered(approval.Answer{Tool: "changes", Input: input, Approved: true})
	for i, c := range []Call{
		{Name: "reads", Withheld: why},
		{Name: "changes", Approval: grant, Withheld: why},
		{Name: "no_such_tool", Withheld: why},
	} {
		c.Store, c.RequestID, c.Actor, c.ID, c.Input = s, "req_withheld", "person", "call_1", input
		res := r.Run(context.Background(), c)
		if res.Status != StatusRefused || res.Ran || !res.Block.IsError || text(res.Block) != why {
			t.Errorf("call %d, of %s: %+v", i, c.Name, res)
		}
	}
	if ran.Load() != 0 {
		t.Errorf("a withheld tool ran %d times", ran.Load())
	}
	got := entries(t, s, "req_withheld")
	if len(got) != 6 {
		t.Fatalf("the audit log holds %d entries for three calls", len(got))
	}
	for i := 1; i < len(got); i += 2 {
		if got[i].Outcome != audit.OutcomeRefused {
			t.Errorf("entry %d ended as %s", i, got[i].Outcome)
		}
	}
	// The same calls, not withheld, run as ever.
	if res := r.Run(context.Background(), Call{Store: s, RequestID: "req_free", Actor: "person", ID: "call_2", Name: "changes", Input: input, Approval: grant}); res.Status != StatusOK || ran.Load() != 1 {
		t.Errorf("the tool, not withheld and approved, gave %+v", res)
	}
}
