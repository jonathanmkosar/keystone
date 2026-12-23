package contextbuild

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"keystone/internal/seam"
)

// pageTurn is a turn that read a page of n characters with a tool.
func pageTurn(ask, id, tool string, n int) []seam.Message {
	return []seam.Message{
		say(seam.RoleUser, ask),
		{Role: seam.RoleAssistant, Blocks: []seam.Block{{Type: seam.BlockToolCall, ID: id, Name: tool, Input: json.RawMessage(`{}`)}}},
		{Role: seam.RoleUser, Blocks: []seam.Block{{Type: seam.BlockToolResult, ID: id, Content: []seam.Block{{Type: seam.BlockText, Text: filler(n)}}}}},
		say(seam.RoleAssistant, "Read."),
	}
}

func resultOf(t *testing.T, req seam.Request, id string) string {
	t.Helper()
	for _, m := range req.Messages {
		for _, b := range m.Blocks {
			if b.Type == seam.BlockToolResult && b.ID == id {
				var text []string
				for _, c := range b.Content {
					text = append(text, c.Text)
				}
				return strings.Join(text, "\n")
			}
		}
	}
	t.Fatalf("the result of %s was not sent", id)
	return ""
}

func TestALongResultIsShortenedOnceItsMessageIsNoLongerTheCurrentOne(t *testing.T) {
	o, b := shipped(t)
	most := o.EarlierResultMaxChars
	if most <= 0 {
		t.Fatal("the shipped setting sends every old result whole")
	}
	var messages []seam.Message
	messages = append(messages, pageTurn("Open the shop.", "old", "browser_snapshot", most*8)...)
	messages = append(messages, pageTurn("How do I write a list?", "skill", "load_skill", most*2)...)
	messages = append(messages, pageTurn("Read the short one.", "short", "browser_snapshot", most)...)
	messages = append(messages, pageTurn("Open the basket.", "now", "browser_snapshot", most*8)[:3]...)
	before, _ := json.Marshal(messages)

	build := func(o Options) (seam.Request, Record) {
		req, rec, err := Build(context.Background(), Input{Model: model(200000, 8000), Budget: b, Options: o, Messages: messages, WholeResults: []string{"load_skill"}})
		if err != nil {
			t.Fatal(err)
		}
		return req, rec
	}
	req, rec := build(o)
	old := resultOf(t, req, "old")
	if !strings.HasPrefix(old, filler(most)) || len(old) > most+300 || !strings.Contains(old, "Shortened by Keystone") {
		t.Errorf("the old page is %d characters: %q", len(old), old[max(0, len(old)-200):])
	}
	for id, n := range map[string]int{"skill": most * 2, "short": most, "now": most * 8} {
		if got := resultOf(t, req, id); got != filler(n) {
			t.Errorf("%s was changed: %d characters, want %d", id, len(got), n)
		}
	}
	if after, _ := json.Marshal(messages); string(after) != string(before) {
		t.Error("the chat's own messages were changed")
	}
	again, _ := build(o)
	a, _ := json.Marshal(req.Messages)
	c, _ := json.Marshal(again.Messages)
	if string(a) != string(c) {
		t.Error("the same chat was sent two ways, which no cache survives")
	}

	o.EarlierResultMaxChars = 0
	whole, wholeRec := build(o)
	if resultOf(t, whole, "old") != filler(most*8) {
		t.Error("zero did not send the result whole")
	}
	if rec.Tokens >= wholeRec.Tokens {
		t.Errorf("shortened, the call is %d tokens, and whole it is %d", rec.Tokens, wholeRec.Tokens)
	}
}
