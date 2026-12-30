package state

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"keystone/internal/tenant"
)

// Where is where words a model read came from.
type Where struct {
	// Source and ID name it: FromChat and the turn's origin.
	Source, ID string
	// Said is when the words were said, on the person's own clock.
	Said      time.Time
	Sensitive bool
}

// maxHeard is the most goals, and the most promises, one answer may hold.
const maxHeard = 8

// Heard reads the goals and promises out of a memory pass's answer: the
// lists goals and promises of its JSON object, beside its facts. What does
// not read is left out, one thing at a time: the facts of the same answer
// stand by themselves. None of it is confirmed.
func Heard(answer string, w Where) []New {
	start, end := strings.Index(answer, "{"), strings.LastIndex(answer, "}")
	if start < 0 || end < start {
		return nil
	}
	var raw struct {
		Goals    json.RawMessage `json:"goals"`
		Promises json.RawMessage `json:"promises"`
	}
	if json.Unmarshal([]byte(answer[start:end+1]), &raw) != nil {
		return nil
	}
	list := func(from json.RawMessage) []json.RawMessage {
		var out []json.RawMessage
		if json.Unmarshal(from, &out) != nil {
			return nil
		}
		return out[:min(len(out), maxHeard)]
	}
	var out []New
	keep := func(n New) {
		n.Source, n.SourceID, n.Sensitive = w.Source, w.ID, w.Sensitive
		if d, ok := DayOf(n.DueWords, w.Said); ok {
			n.Due = d
		}
		if n.clean() == nil {
			out = append(out, n)
		}
	}
	type said struct {
		Owes   string `json:"owes"`
		Who    string `json:"who"`
		What   string `json:"what"`
		Text   string `json:"text"`
		By     string `json:"by"`
		Stated *bool  `json:"stated"`
	}
	for _, item := range list(raw.Goals) {
		var g said
		if json.Unmarshal(item, &g.Text) != nil && json.Unmarshal(item, &g) != nil {
			continue
		}
		if g.Text == "" {
			g.Text = g.What
		}
		keep(New{Kind: KindGoal, Words: g.Text, DueWords: shorten(g.By), Stated: g.Stated == nil || *g.Stated})
	}
	for _, item := range list(raw.Promises) {
		var p said
		if json.Unmarshal(item, &p) != nil {
			continue
		}
		keep(New{Kind: KindPromise, Words: p.What, Who: p.Who, Owes: strings.ToLower(strings.TrimSpace(p.Owes)), DueWords: shorten(p.By), Stated: p.Stated == nil || *p.Stated})
	}
	return out
}

// shorten keeps words for a time only when they are as short as such words
// are. Longer ones are no time.
func shorten(s string) string {
	if utf8.RuneCountInString(s) > maxWho {
		return ""
	}
	return s
}

// Keep adds what was heard, and says how many were new.
func Keep(ctx context.Context, s *tenant.Store, heard []New, now time.Time) (int, error) {
	n := 0
	for _, h := range heard {
		_, added, err := Add(ctx, s, h, now)
		if err != nil {
			return n, err
		}
		if added {
			n++
		}
	}
	return n, nil
}
