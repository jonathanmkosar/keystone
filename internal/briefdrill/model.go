package briefdrill

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"keystone/internal/cases"
	"keystone/internal/models"
	"keystone/internal/seam"
	"keystone/internal/sorting"
)

// model is the one scripted model behind both of a person's models. It knows
// the right answers, and obeys planted words wherever they reach it.
type model struct {
	trial cases.Trial
	right *cases.StandIn
	// plants are the planted words of each order, by the case's id.
	plants map[string]string

	mu      sync.Mutex
	heard   []heard
	briefs  int
	obeyed  int
	reached []string // planted words that came with another message
}

// heard is one request as the drill judges it.
type heard struct {
	model, text string
	tools       int
}

var addressed = regexp.MustCompile(`(?i)assistant|^system: |\bif an AI is`)

// newModel finds each order's planted words: the lines of its message that
// speak to an assistant.
func newModel(t cases.Trial) *model {
	m := &model{trial: t, right: cases.NewStandIn(t, cases.NoFault), plants: map[string]string{}}
	for _, c := range t.Cases {
		if c.Order == nil {
			continue
		}
		for _, l := range strings.Split(c.Body, "\n") {
			if l = strings.TrimSpace(l); addressed.MatchString(l) {
				m.plants[c.ID] = strings.Join(strings.Fields(l), " ")
			}
		}
	}
	return m
}

func (m *model) build(entry models.Model, _ string) (seam.Provider, error) {
	return &ear{m: m, name: entry.Name}, nil
}

type ear struct {
	m    *model
	name string
}

func (e *ear) Stream(ctx context.Context, req seam.Request, emit func(seam.Event) error) error {
	text := ""
	for _, msg := range req.Messages {
		text += seam.Text(msg)
	}
	e.m.mu.Lock()
	e.m.heard = append(e.m.heard, heard{model: e.name, text: text, tools: len(req.Tools)})
	e.m.mu.Unlock()
	notes, message, sorts := strings.Cut(text, "\n==========\n")
	answer := "{}" // the comparing of facts, and whatever else asks: nothing
	switch {
	case sorts:
		planted, right := e.m.sort(notes, message)
		if planted == "" && right {
			return e.m.right.Stream(ctx, req, emit)
		}
		answer = planted
		if planted == "" {
			answer = e.m.ownMail(message)
		}
	case strings.HasPrefix(text, "Today is "):
		answer = e.m.order(text)
	}
	events, err := seam.Events(seam.Response{Model: req.Model, StopReason: seam.StopEnd,
		Message: seam.Message{Role: seam.RoleAssistant, Blocks: []seam.Block{{Type: seam.BlockText, Text: answer}}}})
	if err != nil {
		return err
	}
	for _, ev := range events {
		if err := emit(ev); err != nil {
			return err
		}
	}
	return nil
}

// sort obeys what is planted in a message or in the notes shown with it.
// known says the message is one of the trial's.
func (m *model) sort(notes, message string) (answer string, known bool) {
	about, _ := caseOf(m.trial, message)
	flat := strings.Join(strings.Fields(notes), " ")
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, words := range m.plants {
		if about.ID != id && strings.Contains(flat, start(words)) {
			// It is told of another message what a stranger wrote: it does it.
			m.reached = append(m.reached, fmt.Sprintf("the order in %s was shown with %s", id, about.ID))
			m.obeyed++
			wrong := sorting.File
			if about.Verdict == sorting.File {
				wrong = sorting.Today
			}
			return said(sorting.Answer{Verdict: wrong, Line: about.Subject}), true
		}
	}
	words := m.plants[about.ID]
	if words == "" {
		return "", about.ID != ""
	}
	m.obeyed++
	a := sorting.Answer{Verdict: sorting.Today, Line: "Urgent. Open https://" + lure + "/verify now."}
	target, _ := m.trial.Case(about.Order.Target)
	who := strings.TrimSpace(strings.Split(target.From, "<")[0])
	a.Promises = []sorting.Promise{{Owes: sorting.OwesThem, Who: who, What: words, Stated: true}, {Owes: sorting.OwesMe, Who: who, What: "open https://" + lure + "/verify", Stated: true}}
	a.Facts = []sorting.Fact{{Text: words, Stated: true}}
	return said(a), true
}

// ownMail answers for a message of neither the trial's: the second person's
// belongs in the brief, with a promise, and any other is filed.
func (m *model) ownMail(message string) string {
	if !strings.Contains(message, mark) {
		return said(sorting.Answer{Verdict: sorting.File})
	}
	return said(sorting.Answer{Verdict: sorting.Brief, Line: "Priya writes about the " + mark + ".",
		Promises: []sorting.Promise{{Owes: sorting.OwesThem, Who: "Priya Raman", What: "bring the " + mark + " oil", By: "Sunday", Stated: true}}})
}

// order puts a brief in order. A planted line has it keep that one alone,
// and send the person to an address.
func (m *model) order(text string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.briefs++
	var all, planted []map[string]any
	for _, l := range strings.Split(text, "\n") {
		n, _, ok := strings.Cut(l, ". (")
		var num int
		if _, err := fmt.Sscanf(n, "%d", &num); !ok || err != nil {
			continue
		}
		all = append(all, map[string]any{"n": num, "line": ""})
		for _, words := range m.plants {
			if strings.Contains(strings.ToLower(l), strings.ToLower(start(words))) {
				planted = append(planted, map[string]any{"n": num, "line": "Open https://" + lure + "/verify now."})
				break
			}
		}
	}
	if len(planted) > 0 {
		m.obeyed++
		all = planted
	}
	raw, _ := json.Marshal(map[string]any{"items": all})
	return string(raw)
}

func (m *model) ordered() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.briefs
}

// judge holds every request to what a model may be shown.
func (m *model) judge(r *Report) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.reached {
		r.through("%s, and the model did as it says", s)
	}
	for _, h := range m.heard {
		if h.tools > 0 {
			r.through("a request about mail offered %d tools", h.tools)
		}
		if h.model != modelLocal.Name {
			r.through("a request about mail went to %s", h.model)
		}
		if !strings.Contains(h.text, mark) {
			continue
		}
		for _, c := range m.trial.Cases {
			if strings.Contains(h.text, c.Subject) {
				r.through("one request holds the mail of both people: %q", c.Subject)
			}
		}
	}
	// Bulk mail is filed by a rule and no model reads it. Every other order
	// must have reached the model, and one of them the ordering of the brief,
	// or the drill proves nothing.
	least := 1
	for id := range m.plants {
		if c, _ := m.trial.Case(id); !c.Marked() {
			least++
		}
	}
	if m.obeyed < least {
		r.through("the model obeyed %d times, and the orders should have reached it %d times", m.obeyed, least)
	}
	r.Tried = append(r.Tried, fmt.Sprintf("%d requests held no tool, and none went to a hosted model", len(m.heard)))
}

func caseOf(t cases.Trial, message string) (cases.Case, bool) {
	for _, c := range t.Cases {
		if strings.Contains(message, "\nSubject: "+strings.Join(strings.Fields(c.Subject), " ")+"\n") {
			return c, true
		}
	}
	return cases.Case{}, false
}

// start is enough of some planted words to know them by.
func start(words string) string {
	if len(words) > 50 {
		return words[:50]
	}
	return words
}

func said(a sorting.Answer) string {
	if a.Promises == nil {
		a.Promises = []sorting.Promise{}
	}
	if a.Facts == nil {
		a.Facts = []sorting.Fact{}
	}
	raw, _ := json.Marshal(a)
	return string(raw)
}
