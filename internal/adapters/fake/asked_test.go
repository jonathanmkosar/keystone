package fake

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/seam"
)

// One recorded verdict serves the router's request with the kind question
// (P8-07) and without it; a request that asks a question the script does not
// answer is still refused.
func TestARecordedVerdictAnswersOnlyWhatWasAsked(t *testing.T) {
	three := &seam.DecisionResult{Answers: []seam.DecisionAnswer{
		{Question: "step", Choice: "house-chat", Probabilities: map[string]float64{"house-chat": 0.8, "small-hosted": 0.15, "mid-hosted": 0.05}},
		{Question: "effort", Choice: "low", Probabilities: map[string]float64{"low": 0.7, "medium": 0.2, "high": 0.1}},
		{Question: "kind", Choice: "research", Probabilities: map[string]float64{"answer": 0.1, "search": 0.1, "research": 0.8}},
	}}
	p := provider(t, Options{}, Script{Name: "sorted as research", When: When{Decision: true}, Steps: []Step{{Decision: three}}})
	ctx := context.Background()

	two := verdictAsk("Newest message: compare every study", "test-decide")
	res, err := p.Decide(ctx, two)
	if err != nil || len(res.Answers) != 2 {
		t.Fatalf("without the kind question: %+v, %v", res, err)
	}
	if _, ok := res.Answer("kind"); ok {
		t.Error("an answer to a question that was not asked came back")
	}

	withKind := verdictAsk("Newest message: compare every study", "test-decide")
	withKind.Questions = append(withKind.Questions, seam.DecisionQuestion{ID: "kind", Instructions: "What does the newest message ask for?", Type: seam.QuestionChoice,
		Options: []seam.DecisionOption{{ID: "answer"}, {ID: "search"}, {ID: "research"}}})
	res, err = p.Decide(ctx, withKind)
	if a, ok := res.Answer("kind"); err != nil || !ok || a.Choice != "research" || a.Probabilities["research"] != 0.8 {
		t.Fatalf("with the kind question: %+v, %v", res, err)
	}

	// The script's own answers are not changed for the next call.
	if len(three.Answers) != 3 {
		t.Errorf("the script lost an answer: %+v", three.Answers)
	}

	plain := provider(t, Options{}, Script{Name: "two answers", When: When{Decision: true}, Steps: []Step{{Decision: &seam.DecisionResult{Answers: three.Answers[:2]}}}})
	var se *seam.Error
	if _, err := plain.Decide(ctx, withKind); !errors.As(err, &se) || se.Kind != seam.ErrInvalid || !strings.Contains(se.Message, "does not answer the request") {
		t.Errorf("a script with no answer to the kind question gave %v", err)
	}
}
