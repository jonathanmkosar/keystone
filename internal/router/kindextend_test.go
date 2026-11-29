package router

import (
	"context"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/seam"
)

// In a chat with a finished report (P8-09) the kind question offers a fourth
// kind, extend, described in words of its own, on the same one call, and its
// answer is kept on the record.
func TestTheKindsAfterAReportOfferExtend(t *testing.T) {
	v := &verdicts{answer: func(_ context.Context, req seam.DecisionRequest) (seam.DecisionResult, error) {
		return sorted(req, "mid-hosted", KindExtend, 0.82), nil
	}}
	res, err := Route(context.Background(), Input{Settings: base(), Usable: usable, Verdict: v.fn, Kinds: KindsAfterReport,
		Facts: Facts{Text: "and when does it close in the evening?", Now: now}})
	if err != nil {
		t.Fatal(err)
	}
	if v.calls != 1 || len(v.sent[0].Questions) != 3 {
		t.Fatalf("%d decision calls, asking %+v", v.calls, v.sent[0].Questions)
	}
	q := v.sent[0].Questions[2]
	if got := seam.OptionIDs(q); len(got) != 4 || got[0] != KindAnswer || got[1] != KindSearch || got[2] != KindResearch || got[3] != KindExtend {
		t.Errorf("the kinds after a report are %v", got)
	}
	if d := q.Options[3].Description; d == "" || d == KindExtend {
		t.Errorf("extend is described as %q", d)
	}
	if res.Record.Kind != KindExtend || res.Record.KindProbability != 0.82 {
		t.Errorf("the record keeps %q at %v", res.Record.Kind, res.Record.KindProbability)
	}
	// P8-07's three are unchanged.
	if len(Kinds) != 3 || Kinds[2] != KindResearch {
		t.Errorf("the kinds without a report are %v", Kinds)
	}
}
