package memory

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"keystone/internal/knowledge"
	"keystone/internal/seam"
)

// A page changed by saying what to change (P6-10). The person writes one
// sentence, a model is shown the page and the sentence and writes the page
// again, and what it wrote is saved as any change to the page is. This file
// is the part with no store and no model in it: the settings, the request,
// and reading the answer. docs/architecture/memory-pages.md describes it.

// The settings of a change asked for in words.
const (
	// SettingRevisePrompt is the instructions the model is given.
	SettingRevisePrompt = "knowledge.memory_revise_prompt"
	// SettingReviseMaxOutputTokens is the longest page the model may write.
	SettingReviseMaxOutputTokens = "knowledge.memory_revise_max_output_tokens"
	// SettingReviseAskMaxChars is the longest sentence a person may ask with.
	SettingReviseAskMaxChars = "knowledge.memory_revise_ask_max_chars"
	// SettingReviseTimeout is how long the model has.
	SettingReviseTimeout = "knowledge.memory_revise_timeout"
)

// ErrRevised says the model's answer is not a page written again. The page
// is left as it was.
var ErrRevised = errors.New("memory: the answer is not the page asked for")

// The marks the model's answer is read by, each at the start of a line.
const (
	markTitle   = "TITLE:"
	markSummary = "SUMMARY:"
	markBody    = "BODY:"
)

// ReviseOptions are the settings of a change asked for in words.
type ReviseOptions struct {
	Prompt          string
	MaxOutputTokens int
	AskMaxChars     int
	Timeout         time.Duration
}

// ReadReviseOptions reads the settings through get. A number or a time that
// does not read, or is out of bounds, takes its fallback and is named in
// problems. A prompt that is empty is a problem with no fallback: the
// caller does not ask a model with no instructions.
func ReadReviseOptions(get func(key string) string) (o ReviseOptions, problems []string) {
	number := func(key string, least, most, fallback int) int {
		n, err := strconv.Atoi(strings.TrimSpace(get(key)))
		if err != nil || n < least || n > most {
			problems = append(problems, fmt.Sprintf("the setting %s does not read as a number from %d to %d, so %d is used", key, least, most, fallback))
			return fallback
		}
		return n
	}
	o.Prompt = strings.TrimSpace(get(SettingRevisePrompt))
	if o.Prompt == "" {
		problems = append(problems, "the setting "+SettingRevisePrompt+" is empty, so no page can be changed by asking")
	}
	o.MaxOutputTokens = number(SettingReviseMaxOutputTokens, outputTokensLeast, outputTokensMost, 4000)
	o.AskMaxChars = number(SettingReviseAskMaxChars, 20, 20000, 2000)
	o.Timeout = 2 * time.Minute
	if d, err := time.ParseDuration(strings.TrimSpace(get(SettingReviseTimeout))); err == nil && d >= 5*time.Second && d <= 30*time.Minute {
		o.Timeout = d
	} else {
		problems = append(problems, "the setting "+SettingReviseTimeout+" does not read as a time from 5s to 30m, so 2m is used")
	}
	return o, problems
}

// Ask tidies what the person asked: its line ends plain and no space
// around it. It is ErrInvalid when nothing is left, and ErrTooLarge when it
// is longer than the setting allows.
func (o ReviseOptions) Ask(ask string) (string, error) {
	ask = strings.TrimSpace(strings.ReplaceAll(ask, "\r\n", "\n"))
	switch {
	case ask == "":
		return "", fmt.Errorf("%w: say what to change", knowledge.ErrInvalid)
	case utf8.RuneCountInString(ask) > o.AskMaxChars:
		return "", fmt.Errorf("%w: what to change is longer than %d characters (%s)", ErrTooLarge, o.AskMaxChars, SettingReviseAskMaxChars)
	}
	return ask, nil
}

// ReviseRequest is the model call that asks for a page written again: the
// prompt as the system text, and one message holding the page as it is and
// what the person asked. It has no tools.
func ReviseRequest(o ReviseOptions, was Draft, ask string) seam.Request {
	var b strings.Builder
	b.WriteString("The page as it is now:\n\n")
	b.WriteString(markTitle + " " + was.Title + "\n")
	b.WriteString(markSummary + " " + was.Summary + "\n")
	b.WriteString(markBody + "\n" + was.Body + "\n\n")
	b.WriteString("What the person asks to change:\n" + ask)
	return seam.Request{
		System:          []seam.Block{{Type: seam.BlockText, Text: o.Prompt}},
		Messages:        []seam.Message{{Role: seam.RoleUser, Blocks: []seam.Block{{Type: seam.BlockText, Text: b.String()}}}},
		MaxOutputTokens: o.MaxOutputTokens,
	}
}

// Revised reads the page a model wrote: a line that starts TITLE:, a line
// that starts SUMMARY:, and everything after a line that starts BODY:. A
// fence around the whole answer and words before the first mark are passed
// over. A title or an opening line the model left out stays as it was. An
// answer with no BODY: mark, or with nothing after it, is ErrRevised: the
// page is left as it is rather than emptied.
func Revised(resp seam.Response, was Draft) (Draft, error) {
	text := strings.ReplaceAll(seam.Text(resp.Message), "\r\n", "\n")
	out := was
	lines := strings.Split(text, "\n")
	body := -1
	for i, line := range lines {
		t := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "*#> "))
		t = strings.TrimSpace(strings.ReplaceAll(t, "**", ""))
		if rest, ok := cutMark(t, markBody); ok {
			// The page's words begin after the mark's line, or on it.
			lines[i], body = rest, i
			break
		}
		if rest, ok := cutMark(t, markTitle); ok && rest != "" {
			out.Title = rest
		}
		if rest, ok := cutMark(t, markSummary); ok {
			out.Summary = rest
		}
	}
	if body == -1 {
		return was, fmt.Errorf("%w: it has no line that starts %s", ErrRevised, markBody)
	}
	words := strings.TrimSpace(strings.Join(lines[body:], "\n"))
	words = strings.TrimSpace(strings.TrimSuffix(words, "```"))
	if words == "" && out.Summary == "" {
		return was, fmt.Errorf("%w: the page it wrote has no words", ErrRevised)
	}
	out.Body = words
	return out, nil
}

// cutMark reports whether a line starts with a mark, in any letter case,
// and gives what follows it.
func cutMark(line, mark string) (string, bool) {
	if len(line) < len(mark) || !strings.EqualFold(line[:len(mark)], mark) {
		return "", false
	}
	return strings.TrimSpace(line[len(mark):]), true
}
