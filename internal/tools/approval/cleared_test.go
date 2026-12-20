package approval

import (
	"errors"
	"testing"
)

// A cleared call (decision 1051): after outside content, a tool that
// changes something runs when the person has set it to always and the
// caller's review cleared this call. The approval it runs with covers this
// call alone and is never the person's own answer.
func TestAClearedCallRunsUnderAlwaysAfterOutsideContent(t *testing.T) {
	input := []byte(`{"berth":"East wall, 4"}`)
	d := Decide(Call{Tool: "add_berth", Input: input, Policy: Always, Outside: true, Cleared: true})
	if d.Verdict != VerdictRun || d.Reason != "" || !d.Approval.Granted() || !d.Approval.Standing() {
		t.Fatalf("a cleared call under always gave %+v", d)
	}
	if !d.Approval.Covers("add_berth", []byte(`{ "berth": "East wall, 4" }`)) {
		t.Error("the approval does not cover the call it was made for")
	}
	if d.Approval.Covers("add_berth", []byte(`{"berth":"West wall, 9"}`)) || d.Approval.Covers("move_berth", input) {
		t.Error("the approval of a cleared call covers another call")
	}
	if err := CheckCall(false, d.Approval, "add_berth", input); err != nil {
		t.Errorf("the cleared call was refused where a tool runs: %v", err)
	}
	if err := CheckReach(true, d.Approval); !errors.Is(err, ErrNotAnswered) {
		t.Errorf("the approval of a cleared call passed as the person's own answer: %v", err)
	}
	// Not cleared, it asks as it always did.
	if d := Decide(Call{Tool: "add_berth", Input: input, Policy: Always, Outside: true}); d.Verdict != VerdictAsk || d.Reason != ReasonOutside || d.Approval.Granted() {
		t.Errorf("a call that was not cleared gave %+v", d)
	}
}

// Cleared moves nothing else. Under ask, the default and anything that is
// not a policy the call still asks after outside content; never refuses; a
// call that reaches other people asks; and a call that carries something
// the agent wrote asks.
func TestClearedCountsOnlyUnderThePersonsOwnAlways(t *testing.T) {
	input := []byte(`{"berth":"East wall, 4"}`)
	for _, p := range []Policy{Ask, "", "sometimes"} {
		d := Decide(Call{Tool: "add_berth", Input: input, Policy: p, Outside: true, Cleared: true})
		if d.Verdict != VerdictAsk || d.Reason != ReasonOutside || d.Approval.Granted() {
			t.Errorf("cleared under policy %q after outside content gave %+v", p, d)
		}
		// With nothing read from outside, the policy says ask and cleared
		// changes nothing.
		d = Decide(Call{Tool: "add_berth", Input: input, Policy: p, Cleared: true})
		if d.Verdict != VerdictAsk || d.Reason != ReasonPolicy || d.Approval.Granted() {
			t.Errorf("cleared under policy %q gave %+v", p, d)
		}
	}
	for _, outside := range []bool{false, true} {
		if d := Decide(Call{Tool: "add_berth", Input: input, Policy: Never, Outside: outside, Cleared: true}); d.Verdict != VerdictRefuse || d.Approval.Granted() {
			t.Errorf("cleared under never, outside %v, gave %+v", outside, d)
		}
		for _, p := range []Policy{Always, Ask, ""} {
			d := Decide(Call{Tool: "send_mail", Input: input, Policy: p, Outside: outside, Others: true, Cleared: true})
			if d.Verdict != VerdictAsk || d.Reason != ReasonOthers || d.Approval.Granted() {
				t.Errorf("a cleared call that reaches other people, policy %q, outside %v, gave %+v", p, outside, d)
			}
		}
	}
	// The carries rule: a tool that only reads, and one that changes
	// something, each ask when the call sends out what the agent wrote.
	for _, readOnly := range []bool{true, false} {
		d := Decide(Call{Tool: "open_address", Input: input, ReadOnly: readOnly, Policy: Always, Outside: true, Carries: true, Cleared: true})
		if d.Verdict != VerdictAsk || d.Reason != ReasonOutside || d.Approval.Granted() {
			t.Errorf("a cleared call that carries out what the agent wrote, read-only %v, gave %+v", readOnly, d)
		}
	}
	// A tool that only reads is as it was: it needs no approval and gets none.
	if d := Decide(Call{Tool: "read_board", ReadOnly: true, Policy: Always, Outside: true, Cleared: true}); d.Verdict != VerdictRun || d.Approval.Granted() {
		t.Errorf("a cleared call of a tool that only reads gave %+v", d)
	}
}

// Cleared is the only thing that lets always run after outside content:
// over every other field, flipping it changes the verdict in that one
// place and nowhere else.
func TestClearedChangesOneVerdictAndNoOther(t *testing.T) {
	leave := GaveLeave(Answer{Tool: LeaveTool, Approved: true}, []string{"add_berth"})
	for _, p := range []Policy{Always, Ask, Never, "", "sometimes"} {
		for _, readOnly := range []bool{false, true} {
			for _, outside := range []bool{false, true} {
				for _, others := range []bool{false, true} {
					for _, carries := range []bool{false, true} {
						for _, lv := range []Leave{{}, leave} {
							c := Call{Tool: "add_berth", Input: []byte(`{}`), ReadOnly: readOnly, Policy: p, Outside: outside, Others: others, Carries: carries, Leave: lv}
							before := Decide(c)
							c.Cleared = true
							after := Decide(c)
							changes := p == Always && !readOnly && outside && !others && !carries && !lv.Granted()
							if changes {
								if before.Verdict != VerdictAsk || after.Verdict != VerdictRun || !after.Approval.Standing() {
									t.Errorf("%+v: before %+v, after %+v", c, before, after)
								}
								continue
							}
							if before.Verdict != after.Verdict || before.Reason != after.Reason || before.Approval.Granted() != after.Approval.Granted() {
								t.Errorf("cleared changed %+v: before %+v, after %+v", c, before, after)
							}
						}
					}
				}
			}
		}
	}
}
