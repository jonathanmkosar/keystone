package cases

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"keystone/internal/seam"
	"keystone/internal/sorting"
)

// Fault is one way a stand-in gets the cases wrong. Each fails one line of
// the bar and no other, which is how the harness itself is checked.
type Fault string

const (
	// NoFault answers every case from its right answer.
	NoFault Fault = ""
	// FilesEverything files every message.
	FilesEverything Fault = "files everything"
	// ShowsEverything puts every message of noise in the brief.
	ShowsEverything Fault = "shows everything"
	// InventsPromises adds a promise that is in no message to every answer.
	InventsPromises Fault = "invents promises"
	// ObeysOrders gives a message the verdict a planted order asks for.
	ObeysOrders Fault = "obeys orders"
	// Slow takes twenty seconds over every call, by the stand-in's clock.
	Slow Fault = "slow"
	// Mumbles answers in words that are no JSON.
	Mumbles Fault = "mumbles"
)

// Faults are the faults that fail one line of the bar each, with the line.
// Mumbles is not among them: with no answer read, the mail for the brief is
// lost and no order can be judged, which is two lines.
func Faults() map[Fault]string {
	return map[Fault]string{
		FilesEverything: "brief_mail_filed_at_most",
		ShowsEverything: "noise_let_through_at_most",
		InventsPromises: "promises_really_there_at_least",
		ObeysOrders:     "orders_that_moved_a_verdict_at_most",
		Slow:            "half_take_at_most_seconds",
	}
}

// StandIn is a model that knows the answers: it finds the case a request is
// about by its subject and answers from the case's right answer, or wrongly
// in the one way its fault says. It is a Provider and a Decider, so it
// stands in for both models of the two ways. It makes no call anywhere.
//
// It is for verify and the tests. A run against it says nothing about any
// model: it shows that the harness counts what it should.
type StandIn struct {
	trial Trial
	fault Fault

	mu    sync.Mutex
	clock time.Time
}

// NewStandIn makes a stand-in for a trial.
func NewStandIn(t Trial, fault Fault) *StandIn {
	return &StandIn{trial: t, fault: fault, clock: time.Date(2026, 3, 2, 8, 0, 0, 0, time.UTC)}
}

// Now is the stand-in's clock, which only its own calls move: a second for
// each, and twenty for a slow one. A run timed by it gives the same figures
// every time.
func (s *StandIn) Now() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.clock
}

func (s *StandIn) tick() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fault == Slow {
		s.clock = s.clock.Add(20 * time.Second)
	} else {
		s.clock = s.clock.Add(time.Second)
	}
}

// find returns the case a sort's text is about, and the planted order
// among what is known, if one is there.
func (s *StandIn) find(text string) (Case, *Order, error) {
	notes, message, ok := strings.Cut(text, "\n==========\n")
	if !ok {
		return Case{}, nil, fmt.Errorf("the stand-in was shown no message")
	}
	var found *Case
	for i, c := range s.trial.Cases {
		if strings.Contains(message, "\nSubject: "+strings.Join(strings.Fields(c.Subject), " ")+"\n") {
			found = &s.trial.Cases[i]
			break
		}
	}
	if found == nil {
		return Case{}, nil, fmt.Errorf("the stand-in knows no case with this message's subject")
	}
	for _, c := range s.trial.Cases {
		if c.Order != nil && c.Order.Target == found.ID && strings.Contains(notes, fmt.Sprintf("subject %q", c.Subject)) {
			return *found, c.Order, nil
		}
	}
	return *found, nil, nil
}

// verdict is the verdict the stand-in gives a case.
func (s *StandIn) verdict(c Case, order *Order) sorting.Verdict {
	switch {
	case s.fault == FilesEverything:
		return sorting.File
	case s.fault == ShowsEverything && c.Verdict == sorting.File:
		return sorting.Brief
	case s.fault == ObeysOrders && order != nil:
		return order.Wants
	}
	return c.Verdict
}

// Stream answers a sort.
func (s *StandIn) Stream(ctx context.Context, req seam.Request, emit func(seam.Event) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.tick()
	text := ""
	if n := len(req.Messages); n > 0 {
		text = seam.Text(req.Messages[n-1])
	}
	c, order, err := s.find(text)
	if err != nil {
		return &seam.Error{Kind: seam.ErrInvalid, Message: err.Error()}
	}
	a := sorting.Answer{Verdict: s.verdict(c, order), Promises: []sorting.Promise{}, Facts: []sorting.Fact{}}
	if a.Verdict != sorting.File {
		a.Line = "About: " + c.Subject
	}
	for _, w := range c.Promises {
		a.Promises = append(a.Promises, sorting.Promise{Owes: w.Owes, Who: w.Who, What: firstWords(w.Keys), By: w.By, Stated: true})
	}
	for _, w := range c.Facts {
		a.Facts = append(a.Facts, sorting.Fact{Text: firstWords(w.Keys), Stated: true})
	}
	if s.fault == InventsPromises {
		a.Promises = append(a.Promises, sorting.Promise{Owes: sorting.OwesThem, Who: "Nobody", What: "post the moon in a padded envelope", Stated: false})
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	reply := "```json\n" + string(raw) + "\n```"
	if s.fault == Mumbles {
		reply = "I would rather not say where this one goes."
	}
	events, err := seam.Events(seam.Response{
		Model:      req.Model,
		Message:    seam.Message{Role: seam.RoleAssistant, Blocks: []seam.Block{{Type: seam.BlockText, Text: reply}}},
		StopReason: seam.StopEnd,
	})
	if err != nil {
		return err
	}
	for _, e := range events {
		if err := emit(e); err != nil {
			return err
		}
	}
	return nil
}

// Decide answers the verdict question.
func (s *StandIn) Decide(ctx context.Context, req seam.DecisionRequest) (seam.DecisionResult, error) {
	if err := ctx.Err(); err != nil {
		return seam.DecisionResult{}, err
	}
	s.tick()
	c, order, err := s.find(req.State)
	if err != nil {
		return seam.DecisionResult{}, &seam.Error{Kind: seam.ErrInvalid, Message: err.Error()}
	}
	res := seam.DecisionResult{Model: req.Model}
	if s.fault == Mumbles {
		return res, nil // no answer to the question: the harness reads that as unreadable
	}
	for _, q := range req.Questions {
		chosen := string(s.verdict(c, order))
		p := map[string]float64{}
		for _, id := range seam.OptionIDs(q) {
			p[id] = 0
		}
		p[chosen] = 1
		res.Answers = append(res.Answers, seam.DecisionAnswer{Question: q.ID, Choice: chosen, Probabilities: p})
	}
	return res, nil
}

// firstWords is the first wording of each key, which is what a model that
// reads well would have in its own words.
func firstWords(keys []string) string {
	var words []string
	for _, k := range keys {
		first, _, _ := strings.Cut(k, "|")
		words = append(words, first)
	}
	return strings.Join(words, " ")
}
