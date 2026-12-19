package approval

import "testing"

// Every tool here is invented.

func leaveFor(tools []string) Leave {
	return GaveLeave(Answer{Tool: LeaveTool, Input: []byte(`{"task":"x"}`), Approved: true}, tools)
}

// A leave is a person's own answer to the leave card, and nothing else.
func TestALeaveIsMadeOnlyFromAnApprovedAnswerToTheLeaveCard(t *testing.T) {
	for name, a := range map[string]Answer{
		"declined":     {Tool: LeaveTool, Approved: false},
		"another tool": {Tool: "save_note", Approved: true},
		"no answer":    {},
	} {
		l := GaveLeave(a, []string{"save_note"})
		if l.Granted() || l.covers("save_note") {
			t.Errorf("%s gave a leave", name)
		}
	}
	if (Leave{}).covers("save_note") {
		t.Error("the zero leave covers a call")
	}
	l := leaveFor([]string{" save_note ", LeaveTool, ""})
	if !l.Granted() || !l.covers("save_note") {
		t.Error("an approved answer gave no leave for what it named")
	}
	if l.covers(LeaveTool) || l.covers("send_note") || l.covers("save_note ") {
		t.Error("the leave covers what it did not name")
	}
}

// Under a leave a named call runs without asking, after outside content
// too. What reaches other people, a tool set to never and the leave card
// itself are decided as with no leave.
func TestALeaveLetsNamedCallsRunAndNothingElse(t *testing.T) {
	l := leaveFor([]string{"save_note", "open_page"})
	in := []byte(`{"n":1}`)
	cases := []struct {
		name string
		c    Call
		want Verdict
	}{
		{"a named tool after outside content", Call{Tool: "save_note", Input: in, Outside: true, Leave: l}, VerdictRun},
		{"a named tool under ask", Call{Tool: "save_note", Input: in, Policy: Ask, Leave: l}, VerdictRun},
		{"a named reading call that carries an address", Call{Tool: "open_page", Input: in, ReadOnly: true, Carries: true, Outside: true, Leave: l}, VerdictRun},

		{"a tool it did not name", Call{Tool: "send_note", Input: in, Outside: true, Leave: l}, VerdictAsk},
		{"a call that reaches other people", Call{Tool: "save_note", Input: in, Others: true, Leave: l}, VerdictAsk},
		{"a named tool set to never", Call{Tool: "save_note", Input: in, Policy: Never, Leave: l}, VerdictRefuse},
		{"the leave card itself", Call{Tool: LeaveTool, Input: in, Policy: Ask, Leave: leaveFor([]string{LeaveTool})}, VerdictAsk},
		{"a named tool with no leave", Call{Tool: "save_note", Input: in, Outside: true}, VerdictAsk},
	}
	for _, c := range cases {
		d := Decide(c.c)
		if d.Verdict != c.want {
			t.Errorf("%s: %s, want %s", c.name, d.Verdict, c.want)
			continue
		}
		if c.want != VerdictRun {
			if d.Approval.Granted() {
				t.Errorf("%s: an approval was made for a call that does not run", c.name)
			}
			continue
		}
		// What runs under a leave carries an approval for that call alone,
		// and never one that passes as the person's own answer to it.
		if c.c.ReadOnly {
			continue
		}
		if err := CheckCall(false, d.Approval, c.c.Tool, c.c.Input); err != nil {
			t.Errorf("%s: its approval does not cover it: %v", c.name, err)
		}
		if CheckCall(false, d.Approval, c.c.Tool, []byte(`{"n":2}`)) == nil || CheckCall(false, d.Approval, "send_note", c.c.Input) == nil {
			t.Errorf("%s: its approval covers another call", c.name)
		}
		if !d.Approval.Standing() || CheckReach(true, d.Approval) == nil {
			t.Errorf("%s: its approval passes as the person's own answer to the call", c.name)
		}
	}
}
