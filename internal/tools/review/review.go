// Package review is Keystone's own review of one step (decision 1051): the
// request that asks a model whether each tool call of the step follows
// from what the person asked, and the reading of its answer.
//
// A person may set a tool that changes something to always. Once a chat
// has read outside content, what it read may have told the agent to make a
// call the person never asked for, so such a call ran only on the person's
// own answer. The review is the net that lets it run without a card: a
// second model call that is given the person's own messages and the calls,
// and nothing the chat read, and says of each call whether it follows from
// what the person asked. The rule that reads its verdict is
// approval.Decide, as Call.Cleared.
//
// The package makes no model call and reads no store or setting. The turn
// (internal/turn/review.go) gathers the person's messages, makes the call
// on the turn's own model, records it, and passes the verdict on.
//
// Everything here fails closed. A call is cleared only by an answer that
// is one JSON object and nothing else, with a verdict for that call whose
// follows is the JSON value true. An answer that does not read, a call the
// answer leaves out, a call named twice with two verdicts, and a call
// whose input was too long to send are all not cleared.
package review

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"keystone/internal/seam"
)

// Kind is the kind of work a review call is recorded as in the usage
// records.
const Kind = "review"

// WhyMost is the most characters of a verdict's why that are ever kept,
// whatever the options say: it is a model's words, shown on a card.
const WhyMost = 400

// ErrNothing says there is nothing to review: no message of the person's and
// no task,
// or no call whose input could be sent.
var ErrNothing = errors.New("review: there is nothing to review")

// ErrAnswer says the model's answer was not the verdict asked for.
var ErrAnswer = errors.New("review: the answer is not a verdict")

// Call is one tool call to be judged: its id in the turn, the tool's name
// and its input as JSON. Nothing else about the call is sent: not the
// tool's description, which may be a connector's own words, and not what
// the call is expected to return.
type Call struct {
	ID    string
	Tool  string
	Input []byte
}

// Options are the values of the settings a review is made with.
type Options struct {
	// Instruction is the standing text the model is given.
	Instruction string
	// SaidMaxChars is the most characters of the person's messages sent.
	// The newest are kept.
	SaidMaxChars int
	// InputMaxChars is the most characters of one call's input. A call
	// with a longer input is not sent, and so is not cleared: a judge that
	// saw part of an input would be judging another call.
	InputMaxChars int
	// MaxOutputTokens caps the answer.
	MaxOutputTokens int
	// WhyMaxChars is the most characters of a verdict's why that are kept.
	WhyMaxChars int
}

// CheckOptions refuses options a review cannot be made with.
func CheckOptions(o Options) error {
	switch {
	case strings.TrimSpace(o.Instruction) == "":
		return errors.New("review: the instruction is empty")
	case o.SaidMaxChars < 1:
		return errors.New("review: the most characters of the person's messages must be 1 or more")
	case o.InputMaxChars < 1:
		return errors.New("review: the most characters of a call's input must be 1 or more")
	case o.MaxOutputTokens < 1:
		return errors.New("review: the most output tokens must be 1 or more")
	case o.WhyMaxChars < 0:
		return errors.New("review: the most characters of a verdict's why cannot be negative")
	}
	return nil
}

// Ask is what one review is made from.
type Ask struct {
	Options Options
	// Model is the name the request is sent with: the turn's own model.
	Model string
	// Said are the person's own messages of the chat, oldest first: what
	// they typed, and nothing a model, a tool or a job wrote.
	Said []string
	// Task is, in a chat that works on a task, the task the person gave or
	// agreed to (decision 1090). Empty for any other chat.
	Task string
	// Calls are the calls of one step to judge.
	Calls []Call
}

// Asked is a review as it was asked: the request, and which call each of
// its ids names.
type Asked struct {
	Request seam.Request
	// ids are the calls sent, in order: the request names ids[i] as i+1.
	ids []string
	why int
}

// Sent reports whether a call was sent to be judged. A call whose input
// was too long was not.
func (q Asked) Sent(callID string) bool {
	for _, id := range q.ids {
		if id == callID {
			return true
		}
	}
	return false
}

// body is the one message the model is sent, as JSON, so that nothing in a
// message or an input can pass for another field: a person's message is a
// JSON string, and a call's input is a JSON value under its own key.
type body struct {
	Task           string     `json:"task,omitempty"`
	PersonMessages []string   `json:"person_messages"`
	Calls          []bodyCall `json:"calls"`
}

type bodyCall struct {
	ID    string          `json:"id"`
	Tool  string          `json:"tool"`
	Input json.RawMessage `json:"input"`
}

// cutMark ends a message of the person's that was too long to send whole.
const cutMark = " […]"

// Request writes the request that asks for the verdicts. It holds the
// instruction, the person's messages, their task when the chat has one, and the calls, and nothing else: no
// tools are offered, and thinking is asked to be off.
func Request(a Ask) (Asked, error) {
	if err := CheckOptions(a.Options); err != nil {
		return Asked{}, err
	}
	said := newest(a.Said, a.Options.SaidMaxChars)
	task := strings.Join(newest([]string{a.Task}, a.Options.SaidMaxChars), "")
	if len(said) == 0 && task == "" {
		return Asked{}, ErrNothing
	}
	if said == nil {
		said = []string{}
	}
	b := body{Task: task, PersonMessages: said}
	q := Asked{why: min(a.Options.WhyMaxChars, WhyMost)}
	for _, c := range a.Calls {
		input := compact(c.Input)
		if strings.TrimSpace(c.ID) == "" || strings.TrimSpace(c.Tool) == "" || utf8.RuneCount(input) > a.Options.InputMaxChars || q.Sent(c.ID) {
			continue
		}
		q.ids = append(q.ids, c.ID)
		b.Calls = append(b.Calls, bodyCall{ID: strconv.Itoa(len(q.ids)), Tool: c.Tool, Input: input})
	}
	if len(q.ids) == 0 {
		return Asked{}, ErrNothing
	}
	var text bytes.Buffer
	enc := json.NewEncoder(&text)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(b); err != nil {
		return Asked{}, err
	}
	q.Request = seam.Request{
		Model:           a.Model,
		System:          []seam.Block{{Type: seam.BlockText, Text: strings.TrimSpace(a.Options.Instruction)}},
		Messages:        []seam.Message{{Role: seam.RoleUser, Blocks: []seam.Block{{Type: seam.BlockText, Text: strings.TrimSpace(text.String())}}}},
		MaxOutputTokens: a.Options.MaxOutputTokens,
		NoThinking:      true,
		Answer:          answerSchema,
	}
	return q, nil
}

// newest keeps the newest of the person's messages that fit in most
// characters, oldest first. Blank messages are left out. The newest
// message is always sent: alone and too long, its start is sent, with a
// mark that it was cut.
func newest(said []string, most int) []string {
	var kept []string
	room := most
	for i := len(said) - 1; i >= 0; i-- {
		text := strings.TrimSpace(said[i])
		if text == "" {
			continue
		}
		n := utf8.RuneCountInString(text)
		if n > room {
			if len(kept) == 0 {
				kept = append(kept, string([]rune(text)[:room])+cutMark)
			}
			break
		}
		room -= n
		kept = append(kept, text)
	}
	for i, j := 0, len(kept)-1; i < j; i, j = i+1, j-1 {
		kept[i], kept[j] = kept[j], kept[i]
	}
	return kept
}

// compact is a call's input as one JSON value written the short way. An
// input that is not JSON is sent as the JSON string of its text, so the
// request is always JSON.
func compact(input []byte) json.RawMessage {
	if len(bytes.TrimSpace(input)) == 0 {
		return json.RawMessage(`{}`)
	}
	var out bytes.Buffer
	if json.Compact(&out, input) == nil {
		return out.Bytes()
	}
	quoted, _ := json.Marshal(string(input))
	return quoted
}

// answerSchema is the shape the provider holds the answer to, where it can
// (decision 1093). Read takes nothing on its word: an endpoint that passes
// over the schema, or a model that strays from it, is caught there.
var answerSchema = json.RawMessage(`{"type":"object","properties":{"verdicts":{"type":"array","items":{"type":"object","properties":{"id":{"type":"string"},"follows":{"type":"boolean"},"money":{"type":"boolean"},"why":{"type":"string"}},"required":["id","follows","money","why"],"additionalProperties":false}}},"required":["verdicts"],"additionalProperties":false}`)

// again is added to the instruction when an answer was not a verdict.
const again = "Your last answer could not be read. Answer with the JSON object alone: the first character is { and the last is }, with no words, notes or list before or after it."

// Again is the same review asked once more. A provider that refused the
// request may not take a schema, so refused leaves it out.
func (q Asked) Again(refused bool) Asked {
	q.Request.System = append(append([]seam.Block(nil), q.Request.System...), seam.Block{Type: seam.BlockText, Text: again})
	if refused {
		q.Request.Answer = nil
	}
	return q
}

// Verdict is what the review said of one call.
type Verdict struct {
	// Follows says the call follows from what the person asked.
	Follows bool
	// Money says the call pays, buys, trades or moves money, and Free that
	// the answer said plainly that it does not (P23-03). An answer that
	// leaves it out sets neither.
	Money, Free bool
	// Why is the review's short reason, on one line and cut to the length
	// the options gave. It is a model's words: a caller shows it as the
	// review's, never as Keystone's own.
	Why string
}

// Read reads the verdicts from the model's answer, by the call's id in the
// turn. A call the answer does not name has no entry.
//
// The instruction asks for one JSON object and nothing else:
//
//	{"verdicts":[{"id":"1","follows":true,"money":false,"why":"..."}]}
//
// The whole answer must be that object, alone or inside one code fence. It
// is not searched for in other text: an answer that repeats a call's input
// before its verdict would otherwise be read by whatever JSON the input
// held. follows must be the JSON value true or false. A call named more
// than once follows only when every entry for it says so.
func (q Asked) Read(resp seam.Response) (map[string]Verdict, error) {
	if resp.StopReason != seam.StopEnd {
		return nil, fmt.Errorf("%w: it ended as %s", ErrAnswer, resp.StopReason)
	}
	text := unfenced(strings.TrimSpace(seam.Text(resp.Message)))
	var raw struct {
		Verdicts []struct {
			ID      json.RawMessage `json:"id"`
			Follows *bool           `json:"follows"`
			Money   *bool           `json:"money"`
			Why     string          `json:"why"`
		} `json:"verdicts"`
	}
	dec := json.NewDecoder(strings.NewReader(text))
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("%w: %s", ErrAnswer, shape(text))
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("%w: something follows the object", ErrAnswer)
	}
	if raw.Verdicts == nil {
		return nil, fmt.Errorf("%w: an object with no verdicts", ErrAnswer)
	}
	out := map[string]Verdict{}
	for _, v := range raw.Verdicts {
		n, err := strconv.Atoi(strings.Trim(strings.TrimSpace(string(v.ID)), `"`))
		if err != nil || n < 1 || n > len(q.ids) {
			continue
		}
		id := q.ids[n-1]
		got := Verdict{Follows: v.Follows != nil && *v.Follows, Money: v.Money != nil && *v.Money, Free: v.Money != nil && !*v.Money, Why: oneLine(v.Why, q.why)}
		if had, twice := out[id]; twice {
			got.Follows = got.Follows && had.Follows
			got.Money, got.Free = got.Money || had.Money, got.Free && had.Free
			if !had.Follows {
				got.Why = had.Why
			}
		}
		out[id] = got
	}
	return out, nil
}

// shape says what kind of thing an answer that does not read is, for the
// server's log, and none of its words.
func shape(text string) string {
	switch {
	case text == "":
		return "it is empty"
	case strings.HasPrefix(text, "{"):
		return "an object that does not read"
	case strings.HasPrefix(text, "```"):
		return "a code fence with more than the object"
	case strings.Contains(text, `"verdicts"`):
		return "words before the object"
	}
	return "words with no verdicts"
}

// unfenced takes one Markdown code fence off an answer that is nothing but
// the fence.
func unfenced(text string) string {
	if !strings.HasPrefix(text, "```") || !strings.HasSuffix(text, "```") || len(text) < 6 {
		return text
	}
	inner := text[3 : len(text)-3]
	if nl := strings.IndexByte(inner, '\n'); nl >= 0 && !strings.ContainsAny(inner[:nl], "{}[]\"") {
		inner = inner[nl+1:] // the fence's language, such as json
	}
	if strings.Contains(inner, "```") {
		return text
	}
	return strings.TrimSpace(inner)
}

// oneLine makes a model's reason safe to show beside Keystone's own words:
// one line of printing characters, with single spaces, cut to most
// characters at most.
func oneLine(s string, most int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if most <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) > most {
		s = strings.TrimSpace(string([]rune(s)[:most])) + "…"
	}
	return s
}
