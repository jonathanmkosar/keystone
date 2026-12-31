package approval

import "testing"

// A request is its own approval (P23-03): what the person asked for runs
// with no card, and nothing else does that did not before.
func TestARequestIsItsOwnApproval(t *testing.T) {
	in := []byte(`{"to":["dana@quay.example"]}`)
	asked := Call{Tool: "gmail_send", Input: in, Outside: true, Others: true, Mandate: true, Cleared: true, Named: true}
	with := func(change func(*Call)) Call { c := asked; change(&c); return c }
	for _, c := range []struct {
		name   string
		call   Call
		want   Verdict
		reason Reason
	}{
		{"to somebody they named", asked, VerdictRun, ""},
		{"the same, set to always", with(func(c *Call) { c.Policy = Always }), VerdictRun, ""},
		{"the same, set to ask", with(func(c *Call) { c.Policy = Ask }), VerdictAsk, ReasonOthers},
		{"the same, set to never", with(func(c *Call) { c.Policy = Never }), VerdictRefuse, ReasonPolicy},
		{"the same, a policy that is none", with(func(c *Call) { c.Policy = "sometimes" }), VerdictAsk, ReasonOthers},
		{"somebody they did not name", with(func(c *Call) { c.Named = false }), VerdictAsk, ReasonOthers},
		{"somebody they did not name, though it can be undone", with(func(c *Call) { c.Named, c.Undo = false, true }), VerdictAsk, ReasonOthers},
		{"not cleared", with(func(c *Call) { c.Cleared = false }), VerdictAsk, ReasonOthers},
		{"carries what the agent wrote", with(func(c *Call) { c.Carries = true }), VerdictAsk, ReasonOthers},
		{"requests do not count", with(func(c *Call) { c.Mandate = false }), VerdictAsk, ReasonOthers},
		{"moves money", with(func(c *Call) { c.Money = true }), VerdictAsk, ReasonMoney},
		{"moves money, set to always", with(func(c *Call) { c.Money, c.Policy, c.Others = true, Always, false }), VerdictAsk, ReasonMoney},

		{"a file, after outside content", with(func(c *Call) { c.Others = false }), VerdictRun, ""},
		{"a file, not cleared", with(func(c *Call) { c.Others, c.Cleared = false, false }), VerdictAsk, ReasonOutside},
		{"a file, set to ask", with(func(c *Call) { c.Others, c.Policy = false, Ask }), VerdictAsk, ReasonOutside},
		{"a draft to somebody not named", with(func(c *Call) { c.Others, c.Named, c.Undo = false, false, true }), VerdictRun, ""},
		{"a draft nobody asked for, after outside content", with(func(c *Call) { c.Others, c.Cleared, c.Undo = false, false, true }), VerdictAsk, ReasonOutside},

		{"nothing read, asked for", with(func(c *Call) { c.Others, c.Outside = false, false }), VerdictRun, ""},
		{"nothing read, not asked for", with(func(c *Call) { c.Others, c.Outside, c.Cleared = false, false, false }), VerdictAsk, ReasonPolicy},
		{"nothing read, not asked for, and it can be undone", with(func(c *Call) { c.Others, c.Outside, c.Cleared, c.Undo = false, false, false, true }), VerdictRun, ""},
		{"nothing read, can be undone, set to ask", with(func(c *Call) { c.Others, c.Outside, c.Undo, c.Policy = false, false, true, Ask }), VerdictAsk, ReasonPolicy},
	} {
		d := Decide(c.call)
		if d.Verdict != c.want || d.Reason != c.reason {
			t.Errorf("%s: %s (%s), want %s (%s)", c.name, d.Verdict, d.Reason, c.want, c.reason)
		}
		if d.Verdict == VerdictRun && (!d.Approval.Covers(c.call.Tool, in) || !d.Approval.Standing()) {
			t.Errorf("%s: its approval is not for this call alone, or counts as an answer", c.name)
		}
		if (CheckReach(true, d.Approval) == nil) != (c.call.Others && c.want == VerdictRun) {
			t.Errorf("%s: its approval passes for a call that reaches other people: %v", c.name, CheckReach(true, d.Approval))
		}
	}
}

// Money asks before anything that would let it run, a leave included, and a
// tool that only reads moves none.
func TestMoneyAsksEveryTime(t *testing.T) {
	in := []byte(`{}`)
	l := GaveLeave(Answer{Tool: LeaveTool, Input: []byte(`{"task":"x","tools":["bank_pay"]}`), Approved: true}, []string{"bank_pay"})
	if d := Decide(Call{Tool: "bank_pay", Input: in, Policy: Always, Leave: l, Money: true}); d.Verdict != VerdictAsk || d.Reason != ReasonMoney {
		t.Errorf("a payment under a leave: %+v", d)
	}
	if d := Decide(Call{Tool: "bank_pay", Input: in, Policy: Always, ReadOnly: true, Money: true}); d.Verdict != VerdictRun {
		t.Errorf("a tool that only reads: %+v", d)
	}
}

// Without Mandate the new facts change nothing but money: every verdict is
// the one the rule gave before.
func TestWithoutTheMandateNothingChanged(t *testing.T) {
	bools := []bool{false, true}
	for _, p := range []Policy{"", Always, Ask, Never, "sometimes"} {
		for _, ro := range bools {
			for _, out := range bools {
				for _, others := range bools {
					for _, carries := range bools {
						for _, cleared := range bools {
							was := Call{Tool: "t", Policy: p, ReadOnly: ro, Outside: out, Others: others, Carries: carries, Cleared: cleared}
							now := was
							now.Named, now.Undo = true, true
							if a, b := Decide(was), Decide(now); a != b {
								t.Errorf("%+v: %+v, was %+v", now, b, a)
							}
						}
					}
				}
			}
		}
	}
}
