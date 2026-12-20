package main

import "testing"

// The standing check "step review" passes on this tree: the rule, the
// review's request and its reading, and the settings as shipped.
func TestTheStepReviewCheckPasses(t *testing.T) {
	if p := stepReviewRule(); len(p) > 0 {
		t.Errorf("the rule: %v", p)
	}
	if p := stepReviewRequest(); len(p) > 0 {
		t.Errorf("the review's request and answer: %v", p)
	}
	if p, err := stepReviewSettings(); err != nil || len(p) > 0 {
		t.Errorf("the settings: %v %v", p, err)
	}
}
