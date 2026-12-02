package systemone

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/seam"
)

// The request the score answers below are read against: a score over three
// levels (P14-09).
var scored = seam.DecisionRequest{
	Model: "house-decide", State: "An invented task.",
	Questions: []seam.DecisionQuestion{
		{ID: "tier", Instructions: "Which tier?", Type: seam.QuestionScore, Options: []seam.DecisionOption{
			{ID: "0", Description: "small"}, {ID: "1", Description: "middle"}, {ID: "2", Description: "large"},
		}},
	},
}

// A score question is written as an ordered list of criteria, level 0
// first, and its answer read into a probability for each level and the
// score; the choice is the most probable level.
func TestScoreWire(t *testing.T) {
	raw, err := Body("example-decide:4b", scored)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"model":"example-decide:4b","state":"An invented task.","questions":{"tier":{"type":"score","instructions":"Which tier?","criteria":["small","middle","large"]}}}`
	if string(raw) != want {
		t.Errorf("the body is\n%s\nwant\n%s", raw, want)
	}
	res, err := Read(scored, []byte(`{"answers":{"tier":{"type":"score","score":1.3,"legend":{"0":"small","1":"middle","2":"large"},
		"probabilities":{"0":0.2,"1":0.3,"2":0.5},"confidence":0.1}}}`))
	if err != nil {
		t.Fatal(err)
	}
	a := res.Answers[0]
	if a.Question != "tier" || a.Choice != "2" || a.Score != 1.3 || a.Probabilities["1"] != 0.3 || len(a.Probabilities) != 3 {
		t.Errorf("the answer is %+v", a)
	}
}

// Score answers that do not answer the request are refused, each after one
// call, as an error of the kind other.
func TestMalformedScores(t *testing.T) {
	for name, body := range map[string]string{
		"no score":            `{"answers":{"tier":{"type":"score","probabilities":{"0":0.2,"1":0.3,"2":0.5}}}}`,
		"no probabilities":    `{"answers":{"tier":{"type":"score","score":1}}}`,
		"answered as choice":  `{"answers":{"tier":{"type":"choice","choice":"2","probabilities":{"0":0.2,"1":0.3,"2":0.5}}}}`,
		"a level missing":     `{"answers":{"tier":{"type":"score","score":1,"probabilities":{"0":0.5,"1":0.5}}}}`,
		"a level not asked":   `{"answers":{"tier":{"type":"score","score":1,"probabilities":{"0":0.2,"1":0.3,"2":0.4,"3":0.1}}}}`,
		"not summing to one":  `{"answers":{"tier":{"type":"score","score":1,"probabilities":{"0":0.5,"1":0.5,"2":0.5}}}}`,
		"a score over levels": `{"answers":{"tier":{"type":"score","score":2.5,"probabilities":{"0":0.2,"1":0.3,"2":0.5}}}}`,
		"a negative score":    `{"answers":{"tier":{"type":"score","score":-1,"probabilities":{"0":0.2,"1":0.3,"2":0.5}}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			srv, calls := standIn(t, http.StatusOK, json.RawMessage(body))
			p, err := New(entry(srv.URL), "", quick())
			if err != nil {
				t.Fatal(err)
			}
			_, err = p.Decide(context.Background(), scored)
			var se *seam.Error
			if !errors.As(err, &se) || se.Kind != seam.ErrOther || calls.Load() != 1 {
				t.Errorf("the answer became %v after %d calls, want an error of the kind other after one", err, calls.Load())
			}
		})
	}
	// A score question whose levels are not numbered in order is refused
	// before anything is sent.
	srv, calls := standIn(t, http.StatusOK, json.RawMessage(`{}`))
	p, err := New(entry(srv.URL), "", quick())
	if err != nil {
		t.Fatal(err)
	}
	bad := scored
	bad.Questions = []seam.DecisionQuestion{{ID: "tier", Instructions: "Which tier?", Type: seam.QuestionScore,
		Options: []seam.DecisionOption{{ID: "1", Description: "middle"}, {ID: "0", Description: "small"}}}}
	if _, err := p.Decide(context.Background(), bad); err == nil || !strings.Contains(err.Error(), "numbered") || calls.Load() != 0 {
		t.Errorf("levels out of order: %v after %d calls", err, calls.Load())
	}
}
