package seam

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

// A score question (P14-09): levels numbered from 0 in order, each
// described, and an answer with a probability for each level and a score
// within the levels.
func scoreRequest() DecisionRequest {
	return DecisionRequest{
		Model: "house-decide",
		State: "An invented task: sort the seed packets by month.",
		Questions: []DecisionQuestion{
			{ID: "tier", Instructions: "Which tier?", Type: QuestionScore, Options: []DecisionOption{
				{ID: "0", Description: "small"}, {ID: "1", Description: "fast"}, {ID: "2", Description: "strong"}, {ID: "3", Description: "most capable"},
			}},
		},
	}
}

func scoreAnswer() DecisionAnswer {
	return DecisionAnswer{Question: "tier", Choice: "0", Score: 0.99,
		Probabilities: map[string]float64{"0": 0.41, "1": 0.31, "2": 0.16, "3": 0.12}}
}

func TestScoreQuestionChecks(t *testing.T) {
	if err := ValidateDecisionRequest(scoreRequest()); err != nil {
		t.Fatal(err)
	}
	if got := OptionIDs(scoreRequest().Questions[0]); !reflect.DeepEqual(got, LevelIDs(4)) || !reflect.DeepEqual(got, []string{"0", "1", "2", "3"}) {
		t.Errorf("the levels are %v", got)
	}
	for name, change := range map[string]func(q *DecisionQuestion){
		"one level":           func(q *DecisionQuestion) { q.Options = q.Options[:1] },
		"levels out of order": func(q *DecisionQuestion) { q.Options[1], q.Options[2] = q.Options[2], q.Options[1] },
		"a level not from 0":  func(q *DecisionQuestion) { q.Options = q.Options[1:] },
		"a level by name":     func(q *DecisionQuestion) { q.Options[0].ID = "small" },
		"a level undescribed": func(q *DecisionQuestion) { q.Options[2].Description = "  " },
	} {
		r := scoreRequest()
		change(&r.Questions[0])
		if err := ValidateDecisionRequest(r); err == nil {
			t.Errorf("%s: the request was not refused", name)
		}
	}
}

func TestScoreAnswerChecks(t *testing.T) {
	good := DecisionResult{Model: "house-decide", Answers: []DecisionAnswer{scoreAnswer()}}
	if err := ValidateDecisionResult(scoreRequest(), good); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(a *DecisionAnswer){
		"a level missing":      func(a *DecisionAnswer) { delete(a.Probabilities, "3"); a.Probabilities["2"] = 0.28 },
		"a level not asked":    func(a *DecisionAnswer) { a.Probabilities["4"] = 0 },
		"not summing to one":   func(a *DecisionAnswer) { a.Probabilities["3"] = 0.5 },
		"a score below 0":      func(a *DecisionAnswer) { a.Score = -0.1 },
		"a score above 3":      func(a *DecisionAnswer) { a.Score = 3.2 },
		"a score not a number": func(a *DecisionAnswer) { a.Score = math.NaN() },
		"a choice not the top": func(a *DecisionAnswer) { a.Choice = "1" },
	} {
		a := scoreAnswer()
		change(&a)
		if err := ValidateDecisionResult(scoreRequest(), DecisionResult{Model: "house-decide", Answers: []DecisionAnswer{a}}); err == nil {
			t.Errorf("%s: the answer was not refused", name)
		}
	}
	// A score is only a score question's.
	res := decisionResult()
	res.Answers[0].Score = 0.5
	if err := ValidateDecisionResult(decisionRequest(), res); err == nil || !strings.Contains(err.Error(), "score") {
		t.Errorf("a choice answer with a score: %v", err)
	}
}
