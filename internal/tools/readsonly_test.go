package tools

import (
	"context"
	"encoding/json"
	"testing"
)

// A tool that changes something may say that one call of it only reads
// (P10-11): Run then lets that call go with no approval, and every other
// call of it still needs one. A call that reaches other people never runs
// as one that reads.
func TestACallTheToolSaysOnlyReadsRunsWithNoApproval(t *testing.T) {
	s := newStore(t)
	r := New()
	ran := 0
	err := r.Add(Tool{
		Name:        "lamp_switch",
		Description: "Looks at the lamp, or switches it. A tool for this test.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"look":{"type":"boolean"},"tell":{"type":"boolean"}}}`),
		ReadsOnly: func(in Input) bool {
			var x struct{ Look bool }
			json.Unmarshal(in.Args, &x)
			return x.Look && in.CallID == "call_look" && in.Store == s
		},
		ReachesOthers: func(input json.RawMessage) bool {
			var x struct{ Tell bool }
			json.Unmarshal(input, &x)
			return x.Tell
		},
		Run: func(context.Context, Input) (string, error) { ran++; return "Done.", nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(id, input string) Result {
		return r.Run(context.Background(), Call{Store: s, RequestID: "req", Actor: "person", ID: id, Name: "lamp_switch", Input: json.RawMessage(input)})
	}
	if res := call("call_look", `{"look":true}`); res.Status != StatusOK || ran != 1 {
		t.Errorf("a call the tool says only reads gave %s", res.Status)
	}
	if res := call("call_switch", `{"look":false}`); res.Status != StatusRefused || ran != 1 {
		t.Errorf("a call that changes something, with no approval, gave %s", res.Status)
	}
	if res := call("call_look", `{"look":true,"tell":true}`); res.Status != StatusRefused || ran != 1 {
		t.Errorf("a call that reaches other people ran as one that reads: %s", res.Status)
	}
}
