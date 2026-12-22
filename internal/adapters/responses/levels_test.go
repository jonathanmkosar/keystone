package responses

import (
	"encoding/json"
	"strings"
	"testing"

	"keystone/internal/models"
	"keystone/internal/seam"
)

// TestAnEntryThatListsItsLevelsIsSentThem holds P10-17 for the Responses
// adapter: a listed entry is sent the level by name, moved to the nearest
// it lists; off is effort "none" only for an entry that lists off; an entry
// with no list is sent what it was before.
func TestAnEntryThatListsItsLevelsIsSentThem(t *testing.T) {
	effortOf := func(m models.Model, req seam.Request) string {
		t.Helper()
		p, err := New(m, testKey, testOptions)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := p.body(req)
		if err != nil {
			t.Fatal(err)
		}
		var body struct {
			Reasoning *struct {
				Effort string `json:"effort"`
			} `json:"reasoning"`
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatal(err)
		}
		if body.Reasoning == nil {
			return ""
		}
		return body.Reasoning.Effort
	}
	ask := func(e seam.Effort, off bool) seam.Request {
		return seam.Request{Effort: e, NoThinking: off, Messages: []seam.Message{{Role: seam.RoleUser, Blocks: []seam.Block{{Type: seam.BlockText, Text: "Soup?"}}}}}
	}
	plain := entry("http://127.0.0.1:1/v1", models.CapThinking)
	listed := plain
	listed.ThinkingLevels = []string{"off", "low", "medium", "high", "xhigh"}
	for name, c := range map[string]struct {
		m    models.Model
		req  seam.Request
		want string
	}{
		"listed, xhigh":      {listed, ask(seam.EffortXHigh, false), "xhigh"},
		"listed, max":        {listed, ask(seam.EffortMax, false), "xhigh"},
		"listed, off":        {listed, ask("", true), "none"},
		"no list, xhigh":     {plain, ask(seam.EffortXHigh, false), "high"},
		"no list, off":       {plain, ask("", true), ""},
		"no list, no effort": {plain, ask("", false), ""},
	} {
		if got := effortOf(c.m, c.req); got != c.want {
			t.Errorf("%s: effort %q, want %q", name, got, c.want)
		}
	}
}

// A reply held to a schema (decision 1093).
func TestAnAnswersSchemaIsSent(t *testing.T) {
	raw, err := json.Marshal(wireRequest{Text: &wireText{Format: wireFormat{Type: "json_schema", Name: "answer", Schema: []byte(`{"type":"object"}`), Strict: true}}})
	if err != nil || !strings.Contains(string(raw), `"text":{"format":{"type":"json_schema","name":"answer","schema":{"type":"object"},"strict":true}}`) {
		t.Errorf("sent %s: %v", raw, err)
	}
}
