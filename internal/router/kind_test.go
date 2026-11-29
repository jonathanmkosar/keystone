package router

import (
	"context"
	"errors"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/seam"
)

// sorted is a verdict for req: the step and the effort as answer gives them,
// and the kind question, when it was asked, answered with kind at p.
func sorted(req seam.DecisionRequest, step string, kind string, p float64) seam.DecisionResult {
	plain := req
	plain.Questions = nil
	var kindQ *seam.DecisionQuestion
	for i, q := range req.Questions {
		if q.ID == QuestionKind {
			kindQ = &req.Questions[i]
			continue
		}
		plain.Questions = append(plain.Questions, q)
	}
	res := answer(plain, step, 0.9, "medium")
	if kindQ != nil {
		probs := map[string]float64{}
		ids := seam.OptionIDs(*kindQ)
		for _, id := range ids {
			probs[id] = (1 - p) / float64(len(ids)-1)
		}
		probs[kind] = p
		res.Answers = append(res.Answers, seam.DecisionAnswer{Question: QuestionKind, Choice: kind, Probabilities: probs})
	}
	return res
}

// The kind question (P8-07): asked on the verdict's own call when the caller
// gives the kinds, never otherwise, and its answer kept on the record.
func TestTheKindQuestion(t *testing.T) {
	v := &verdicts{answer: func(_ context.Context, req seam.DecisionRequest) (seam.DecisionResult, error) {
		return sorted(req, "mid-hosted", KindResearch, 0.86), nil
	}}
	res, err := Route(context.Background(), Input{Settings: base(), Usable: usable, Verdict: v.fn, Kinds: Kinds,
		Facts: Facts{Text: "compare every published study on tidal power", Now: now}})
	if err != nil {
		t.Fatal(err)
	}
	if v.calls != 1 {
		t.Fatalf("the kind question made %d decision calls, want the verdict's one", v.calls)
	}
	qs := v.sent[0].Questions
	if len(qs) != 3 || qs[0].ID != QuestionStep || qs[1].ID != QuestionEffort || qs[2].ID != QuestionKind {
		t.Fatalf("the verdict asked %+v", qs)
	}
	if got := seam.OptionIDs(qs[2]); len(got) != 3 || got[0] != KindAnswer || got[1] != KindSearch || got[2] != KindResearch {
		t.Errorf("the kind question offers %v", got)
	}
	for _, o := range qs[2].Options {
		if o.Description == "" || o.Description == o.ID {
			t.Errorf("the kind %s is not described", o.ID)
		}
	}
	if res.Model.Name != "mid-hosted" || res.Record.Kind != KindResearch || res.Record.KindProbability != 0.86 {
		t.Errorf("routed to %s with kind %q at %v", res.Model.Name, res.Record.Kind, res.Record.KindProbability)
	}

	// Not asked: two questions, and no kind on the record, whatever the
	// decision model would have said.
	v = &verdicts{answer: func(_ context.Context, req seam.DecisionRequest) (seam.DecisionResult, error) {
		return sorted(req, "mid-hosted", KindResearch, 0.86), nil
	}}
	res, err = Route(context.Background(), Input{Settings: base(), Usable: usable, Verdict: v.fn, Facts: Facts{Text: "hello", Now: now}})
	if err != nil {
		t.Fatal(err)
	}
	if len(v.sent[0].Questions) != 2 || res.Record.Kind != "" || res.Record.KindProbability != 0 {
		t.Errorf("unasked: questions %+v, kind %q", v.sent[0].Questions, res.Record.Kind)
	}

	// A fourth kind, as P8-09 will add, is offered with its id as its words.
	v = &verdicts{answer: func(_ context.Context, req seam.DecisionRequest) (seam.DecisionResult, error) {
		return sorted(req, "local-chat", "extend", 0.7), nil
	}}
	res, err = Route(context.Background(), Input{Settings: base(), Usable: usable, Verdict: v.fn, Kinds: append(append([]string(nil), Kinds...), "extend"),
		Facts: Facts{Text: "add this year's figures to the report", Now: now}})
	if err != nil {
		t.Fatal(err)
	}
	if got := seam.OptionIDs(v.sent[0].Questions[2]); len(got) != 4 || got[3] != "extend" || res.Record.Kind != "extend" {
		t.Errorf("a fourth kind: offered %v, answered %q", got, res.Record.Kind)
	}
}

// No verdict, no kind: one candidate asks nothing, and a verdict that fails,
// or that leaves the kind question out, is the rules alone, as it always was.
func TestNoVerdictNoKind(t *testing.T) {
	one := base()
	one.Ladder = []Rung{{Name: "local-chat"}}
	v := &verdicts{answer: func(_ context.Context, req seam.DecisionRequest) (seam.DecisionResult, error) {
		return sorted(req, "local-chat", KindResearch, 0.99), nil
	}}
	res, err := Route(context.Background(), Input{Settings: one, Usable: usable, Verdict: v.fn, Kinds: Kinds, Facts: Facts{Text: "q", Now: now}})
	if err != nil || v.calls != 0 || res.Record.Kind != "" {
		t.Errorf("one candidate: %v, %d calls, kind %q", err, v.calls, res.Record.Kind)
	}

	failing := &verdicts{answer: func(context.Context, seam.DecisionRequest) (seam.DecisionResult, error) {
		return seam.DecisionResult{}, errors.New("the decision model broke")
	}}
	res, err = Route(context.Background(), Input{Settings: base(), Usable: usable, Verdict: failing.fn, Kinds: Kinds, Facts: Facts{Text: "q", Now: now}})
	if err != nil || !res.Record.RulesOnly || res.Record.Kind != "" {
		t.Errorf("a failed verdict: %v, %+v", err, res.Record)
	}

	missing := &verdicts{answer: func(_ context.Context, req seam.DecisionRequest) (seam.DecisionResult, error) {
		plain := req
		plain.Questions = req.Questions[:2]
		return answer(plain, "mid-hosted", 0.9, "low"), nil
	}}
	res, err = Route(context.Background(), Input{Settings: base(), Usable: usable, Verdict: missing.fn, Kinds: Kinds, Facts: Facts{Text: "q", Now: now}})
	if err != nil || !res.Record.RulesOnly || res.Record.RulesOnlyWhy != OnlyError || res.Record.Kind != "" {
		t.Errorf("a verdict with no kind: %v, %+v", err, res.Record)
	}
}
