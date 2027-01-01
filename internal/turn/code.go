package turn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"

	"keystone/internal/sandbox"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tools"
	"keystone/internal/tools/approval"
	"keystone/internal/tools/leave"
)

// The calls code makes (P25-01, docs/architecture/sandbox.md). Code a model
// wrote may call the tools its grant names, and each such call goes through
// the same rule as one the model makes itself: the person's policy and hooks,
// what the chat has read, the audit log. Nobody can be asked from inside a
// run, so what would ask is refused, and the model is told to make that call
// itself.

// KeyCodeCalls is the most tool calls one run may make.
const KeyCodeCalls = "code.calls_max"

// notInCode are tools that only read and still are not for code: they start
// other work, ask the person, or change what the next model call sees.
var notInCode = []string{sandbox.ToolName, "run_subagents", "load_tools", leave.Name, ProposeResearchTool, ToolLoadSkill}

// withCode gives a run_code call its way to call other tools.
func (r *Runner) withCode(ctx context.Context, s *tenant.Store, t row, c tools.Call) context.Context {
	if c.Name != sandbox.ToolName {
		return ctx
	}
	most, err := wholeSetting(ctx, s, KeyCodeCalls)
	if err != nil {
		r.logf("turns: %s turn %s: %v", t.requestID, t.ID, err)
	}
	// A run that is stopped may still be in a call while the turn goes on, so
	// it notes what it read in the store and not in the turn's own memory.
	t.approvals = nil
	var made atomic.Int64
	return tools.WithCaller(ctx, func(ctx context.Context, name string, input json.RawMessage) (string, error) {
		n := made.Add(1)
		if n > int64(most) {
			return "", fmt.Errorf("this code made the most calls it may, %d", most)
		}
		return r.codeCall(ctx, s, t, c, n, name, input)
	})
}

func (r *Runner) codeCall(ctx context.Context, s *tenant.Store, t row, from tools.Call, n int64, name string, input json.RawMessage) (string, error) {
	tool, known := r.toolFor(t, name)
	if !known {
		return "", fmt.Errorf("there is no tool named %q", name)
	}
	if !tool.ReadOnly || tool.Reaches(input) || slices.Contains(notInCode, name) {
		return "", fmt.Errorf("code cannot call %s: call it yourself, outside the code", name)
	}
	c := from
	c.ID, c.Name, c.Input = fmt.Sprintf("%s.%d", from.ID, n), name, input
	c.Withheld = r.withholder(ctx, s, t)(name)
	c.Approval = approval.Approval{}
	c.Keep = nil // code is given a tool's words, and cannot look at a picture
	pols, ok := r.toolPolicies(ctx, s)
	pol := pols[name]
	if !ok {
		pol = "unread" // not a policy, so the call asks
	}
	outside, _ := r.readOutside(ctx, s, t)
	d := approval.Decide(approval.Call{Tool: name, Input: input, ReadOnly: true, Policy: pol, Outside: outside,
		Carries: outside && r.carriesOut(ctx, s, t, seam.Block{Type: seam.BlockToolCall, ID: c.ID, Name: name, Input: input})})
	plan := planned{verdict: approval.VerdictRun}
	switch d.Verdict {
	case approval.VerdictRun:
	case approval.VerdictRefuse:
		plan = planned{verdict: approval.VerdictRefuse, refusal: textNever}
	default:
		plan = planned{verdict: approval.VerdictRefuse, refusal: "This call needs the person's word first, and code cannot ask. Call " + name + " yourself, outside the code."}
	}
	res := r.runPlanned(ctx, s, t, c, plan)
	if res.Log != "" {
		r.logf("turns: %s turn %s: %s", t.requestID, t.ID, res.Log)
	}
	text := seam.Text(seam.Message{Blocks: res.Block.Content})
	if res.Block.IsError {
		return "", errors.New(text)
	}
	return text, nil
}
