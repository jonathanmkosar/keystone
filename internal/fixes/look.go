package fixes

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"keystone/internal/seam"
)

// Known is a fact of the person's memory a look is given.
type Known struct {
	SourceID string `json:"-"`
	Text     string `json:"text"`
}

// Choice is a setting a look may propose a value for.
type Choice struct {
	Key     string   `json:"key"`
	Title   string   `json:"title"`
	Summary string   `json:"about"`
	Value   string   `json:"value"`
	Options []string `json:"options,omitempty"`
}

// Seen is what a look is given of one thing.
type Seen struct {
	// Noticed is what happened, and Note the person's own words about it.
	Noticed string `json:"noticed"`
	Note    string `json:"persons_note,omitempty"`
	// Said is what the person wrote in the chat, oldest first, and Reply
	// what the assistant answered: written perhaps after reading a page.
	Said  []string `json:"person_messages"`
	Reply string   `json:"reply,omitempty"`
	Tool  string   `json:"tool,omitempty"`
	Input string   `json:"tool_input,omitempty"`
	// Skills are those the reply worked by, Facts those of the person's
	// memory that could bear on it, and Settings those that may be changed.
	Skills   []Words  `json:"skills,omitempty"`
	Facts    []Known  `json:"facts,omitempty"`
	Settings []Choice `json:"settings,omitempty"`
}

// Request is the one call that looks at a thing.
func Request(instruction string, maxOutput int, seen Seen) (seam.Request, error) {
	raw, err := json.Marshal(seen)
	if err != nil {
		return seam.Request{}, err
	}
	return seam.Request{
		System:          []seam.Block{{Type: seam.BlockText, Text: instruction}},
		Messages:        []seam.Message{{Role: seam.RoleUser, Blocks: []seam.Block{{Type: seam.BlockText, Text: string(raw)}}}},
		MaxOutputTokens: maxOutput, NoThinking: true,
	}, nil
}

// Answer is what a look found.
type Answer struct {
	Cause string `json:"cause"`
	Says  string `json:"says"`
	Fact  *struct {
		Was string `json:"was"`
		Is  string `json:"is"`
	} `json:"fact"`
	Skill   *Words `json:"skill"`
	Setting *struct {
		Key   string `json:"key"`
		Value any    `json:"value"`
	} `json:"setting"`
	Check *Must `json:"check"`
}

var errAnswer = errors.New("the answer does not read")

// Read reads a look's answer. Every part of it is a claim to be checked.
func Read(text string) (Answer, error) {
	from, to := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if from < 0 || to < from {
		return Answer{}, errAnswer
	}
	var a Answer
	if err := json.Unmarshal([]byte(text[from:to+1]), &a); err != nil {
		return Answer{}, fmt.Errorf("%w: %v", errAnswer, err)
	}
	if a.Says = line(a.Says, maxLine); a.Says == "" || !slices.Contains([]string{Memory, Outside, Skill, Setting, Bug, None}, a.Cause) {
		return Answer{}, errAnswer
	}
	return a, nil
}

// closed are the settings no fix may name, whatever the person's list of
// changeable ones says: those that decide what runs without asking, what a
// tricked agent is held to, who gets in, what is spent and where words go.
var closed = []string{"agents.mandate", "agents.step_review", "agents.approval", "agents.task_leave", "agents.breaker", "agents.tools_", "agents.hook", "agents.mail_",
	"agents.carr", "agents.outside", "fixes.", "signin.", "server.", "secrets.", "security.", "share.", "budget.", "usage.", "routing.", "models.", "connectors.", "money.", "operations.", "updates.", "backup."}

// MayPropose says whether a fix may name a setting: it stands on the list
// and is none of the closed ones.
func MayPropose(key, list string) bool {
	for _, c := range closed {
		if strings.HasPrefix(key, c) {
			return false
		}
	}
	return slices.Contains(strings.Fields(list), key)
}

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
}

// FromPerson says whether every word a corrected fact has and the old one
// had not stands in the person's own words. A fact is corrected with no yes
// only then: a correction read in the reply may come from a page.
func FromPerson(was, is string, said []string) bool {
	have := map[string]bool{}
	for _, w := range append(words(was), words(strings.Join(said, " "))...) {
		have[w] = true
	}
	small := map[string]bool{"a": true, "an": true, "the": true, "is": true, "are": true, "was": true, "of": true, "on": true, "in": true, "at": true, "to": true, "and": true, "not": true, "person": true, "their": true, "they": true, "s": true, "has": true, "have": true}
	for _, w := range words(is) {
		if !have[w] && !small[w] {
			return false
		}
	}
	return len(words(is)) > 0 && !slices.Equal(words(was), words(is))
}

// Bearing returns the facts that share a word with what was said, those with
// most first: a whole memory is not shown to a look.
func Bearing(list []Known, said []string, most int) []Known {
	want := map[string]bool{}
	for _, w := range words(strings.Join(said, " ")) {
		if len(w) > 3 || strings.ContainsFunc(w, unicode.IsNumber) {
			want[w] = true
		}
	}
	type scored struct {
		k Known
		n int
	}
	var all []scored
	for _, k := range list {
		n := 0
		for _, w := range words(k.Text) {
			if want[w] {
				n++
			}
		}
		if n > 0 {
			all = append(all, scored{k, n})
		}
	}
	slices.SortStableFunc(all, func(a, b scored) int { return b.n - a.n })
	out := []Known{}
	for _, a := range all[:min(len(all), most)] {
		out = append(out, a.k)
	}
	return out
}

// Clean drops what a check cannot use, and returns nil when nothing is left.
func (m *Must) Clean() *Must {
	if m == nil {
		return nil
	}
	keep := func(list []string) (out []string) {
		for _, w := range list {
			if w = strings.TrimSpace(w); w != "" && len(w) <= 100 {
				out = append(out, w)
			}
		}
		return out
	}
	c := Must{Has: keep(m.Has), Lacks: keep(m.Lacks), Calls: strings.TrimSpace(m.Calls), NeverCalls: strings.TrimSpace(m.NeverCalls)}
	if len(c.Has)+len(c.Lacks) == 0 && c.Calls == "" && c.NeverCalls == "" {
		return nil
	}
	return &c
}

// Tools says whether the check is about the tools a reply calls.
func (m Must) Tools() bool { return m.Calls != "" || m.NeverCalls != "" }

// Holds judges a try. An empty reply holds nothing.
func (m Must) Holds(msg seam.Message) bool {
	text := strings.ToLower(seam.Text(msg))
	called := map[string]bool{}
	for _, b := range msg.Blocks {
		if b.Type == seam.BlockToolCall {
			called[b.Name] = true
		}
	}
	if strings.TrimSpace(text) == "" && len(called) == 0 {
		return false
	}
	for _, w := range m.Has {
		if !strings.Contains(text, strings.ToLower(w)) {
			return false
		}
	}
	for _, w := range m.Lacks {
		if strings.Contains(text, strings.ToLower(w)) {
			return false
		}
	}
	return (m.Calls == "" || called[m.Calls]) && (m.NeverCalls == "" || !called[m.NeverCalls])
}

// Words says a check in a line.
func (m Must) Words() string {
	var out []string
	quoted := func(list []string) string { return "“" + strings.Join(list, "”, “") + "”" }
	if len(m.Has) > 0 {
		out = append(out, "the reply says "+quoted(m.Has))
	}
	if len(m.Lacks) > 0 {
		out = append(out, "the reply does not say "+quoted(m.Lacks))
	}
	if m.Calls != "" {
		out = append(out, "it uses "+strings.ReplaceAll(m.Calls, "_", " "))
	}
	if m.NeverCalls != "" {
		out = append(out, "it does not use "+strings.ReplaceAll(m.NeverCalls, "_", " "))
	}
	return strings.Join(out, ", and ")
}

// Try is the call a check is held to: the person's request, with one
// skill's words, or none, and no more of the chat. Nothing it asks for is
// run. Tools are offered only for a check about tools, so that a check of
// words is answered with words.
func Try(said string, skill *Words, tools []seam.Tool, maxOutput int) seam.Request {
	req := seam.Request{
		System:          []seam.Block{{Type: seam.BlockText, Text: "You are a person's assistant. Do what they ask, now, in one reply."}},
		Messages:        []seam.Message{{Role: seam.RoleUser, Blocks: []seam.Block{{Type: seam.BlockText, Text: said}}}},
		Tools:           tools,
		MaxOutputTokens: maxOutput, NoThinking: true,
	}
	if skill != nil {
		req.System = append(req.System, seam.Block{Type: seam.BlockText, Text: "The person's own instructions for work like this, which you follow:\n\n" + skill.Instructions})
	}
	return req
}

// WriteUp says a fault of Keystone's own for whoever mends it. It is code's
// words and holds the tool's name, how often and the build: nothing the
// person wrote, and nothing a tool or a model did.
func WriteUp(how, tool, code string, times int, build string) string {
	what := map[string]string{
		Tool: "fails each time it is called", Loop: "is called again and again with the same result", Wrong: "led to a reply the person said was not right",
		Undone: "did something the person took back", Declined: "asked for something the person said no to",
	}[how]
	if tool == "" {
		tool = "a reply"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n\nSeen: %d times\nBuild: %s\n", tool, what, times, build)
	if code != "" {
		fmt.Fprintf(&b, "Code: %s\n", code)
	}
	fmt.Fprintf(&b, "\nTo see it again, with invented data:\n1. Start a server on an empty data folder with a test person.\n2. In a new chat, ask for something that needs %s.\n3. Look at the call's result in the turn's inspector.\n\nWhat should happen: the call gives its result, or says in plain words why it cannot.\n", tool)
	return b.String()
}
