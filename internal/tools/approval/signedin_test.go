package approval

import "testing"

// A click or a typing on a signed-in site (P10-09) asks under every policy,
// in a turn that has read nothing, and never runs under a standing
// approval; never still refuses it.
func TestACallOnASignedInSiteAsksUnderEveryPolicy(t *testing.T) {
	in := []byte(`{"element":7,"label":"Add"}`)
	for _, p := range []Policy{"", Always, Ask} {
		for _, outside := range []bool{false, true} {
			d := Decide(Call{Tool: "browser_click", Input: in, ReadOnly: false, Policy: p, Outside: outside, SignedIn: true})
			if d.Verdict != VerdictAsk || d.Reason != ReasonSignedIn || d.Approval.Granted() {
				t.Errorf("policy %q, outside %v: %+v", p, outside, d)
			}
		}
	}
	if d := Decide(Call{Tool: "browser_click", Input: in, Policy: Never, SignedIn: true}); d.Verdict != VerdictRefuse {
		t.Errorf("never on a signed-in site gave %+v", d)
	}
	// A call that reaches other people keeps its own reason.
	if d := Decide(Call{Tool: "browser_click", Input: in, Policy: Always, SignedIn: true, Others: true}); d.Reason != ReasonOthers {
		t.Errorf("a call that reaches others on a signed-in site gave %+v", d)
	}
	// Not on a signed-in site, always still runs in a turn that read nothing.
	if d := Decide(Call{Tool: "browser_click", Input: in, Policy: Always}); d.Verdict != VerdictRun || !d.Approval.Standing() {
		t.Errorf("always off a signed-in site gave %+v", d)
	}
}
