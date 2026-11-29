package approval

import "testing"

// P10-08: get_location only reads, and still asks until the person sets a
// policy. Every other tool's default is as it was.
func TestGetLocationAsksUntilThePersonSetsAPolicy(t *testing.T) {
	if DefaultFor("get_location", true) != Ask || DefaultFor("get_location", false) != Ask {
		t.Error("get_location does not ask by default")
	}
	if DefaultFor("current_time", true) != Always || DefaultFor("send_postcard", false) != Ask {
		t.Error("another tool's default changed")
	}
	d := Decide(Call{Tool: "get_location", Input: []byte(`{}`), ReadOnly: true})
	if d.Verdict != VerdictAsk || d.Reason != ReasonPolicy {
		t.Errorf("get_location with no policy: %+v", d)
	}
	if d := Decide(Call{Tool: "get_location", Input: []byte(`{}`), ReadOnly: true, Policy: Always}); d.Verdict != VerdictRun || d.Approval.Granted() {
		t.Errorf("get_location set to always: %+v", d)
	}
	if d := Decide(Call{Tool: "get_location", ReadOnly: true, Policy: Never}); d.Verdict != VerdictRefuse {
		t.Errorf("get_location set to never: %+v", d)
	}
	// Outside content does not make a tool that only reads ask, and does
	// not make get_location run.
	if d := Decide(Call{Tool: "get_location", ReadOnly: true, Outside: true}); d.Verdict != VerdictAsk {
		t.Errorf("get_location after outside content: %+v", d)
	}
}
