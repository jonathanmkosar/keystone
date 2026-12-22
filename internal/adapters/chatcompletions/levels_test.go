package chatcompletions

import (
	"encoding/json"
	"strings"
	"testing"

	"keystone/internal/models"
	"keystone/internal/seam"
)

// sentEffort is the reasoning_effort a body carries, or "" for none.
func sentEffort(t *testing.T, m models.Model, req seam.Request, setting bool) string {
	t.Helper()
	raw, err := buildBody(m, req, setting)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	s, _ := body["reasoning_effort"].(string)
	return s
}

// TestAnEntryThatListsItsLevelsIsSentThem holds P10-17: an entry that
// lists its thinking levels is sent reasoning_effort by the level's name
// with the global setting off, a level it does not list as the nearest it
// does, and "none" for thinking turned off. An entry with no list keeps
// the setting's meaning.
func TestAnEntryThatListsItsLevelsIsSentThem(t *testing.T) {
	listed := entry("http://harbour.lan:11434")
	listed.Capabilities = []models.Capability{models.CapThinking}
	listed.ThinkingLevels = []string{"off", "low", "medium", "xhigh"}
	plain := listed
	plain.ThinkingLevels = nil
	noOff := listed
	noOff.ThinkingLevels = []string{"low", "medium", "high"}
	at := func(e seam.Effort) seam.Request { r := ask("Soup?"); r.Effort = e; return r }
	off := ask("Soup?")
	off.NoThinking = true

	for name, c := range map[string]struct {
		m       models.Model
		req     seam.Request
		setting bool
		want    string
	}{
		"listed, a level it lists":       {listed, at(seam.EffortXHigh), false, "xhigh"},
		"listed, a level it does not":    {listed, at(seam.EffortMax), false, "xhigh"},
		"listed, high between two":       {listed, at(seam.EffortHigh), false, "medium"},
		"listed, off":                    {listed, off, false, "none"},
		"listed, no effort asked":        {listed, ask("Soup?"), false, ""},
		"listed without off, off":        {noOff, off, false, ""},
		"no list, setting off":           {plain, at(seam.EffortHigh), false, ""},
		"no list, setting on":            {plain, at(seam.EffortMax), true, "max"},
		"no list, off is not translated": {plain, off, true, ""},
	} {
		if got := sentEffort(t, c.m, c.req, c.setting); got != c.want {
			t.Errorf("%s: reasoning_effort %q, want %q", name, got, c.want)
		}
	}
}

// A reply held to a schema (decision 1093).
func TestAnAnswersSchemaIsSent(t *testing.T) {
	m := models.Model{Name: "m", ProviderModel: "m", OutputLimit: 100}
	req := seam.Request{Messages: []seam.Message{{Role: seam.RoleUser, Blocks: []seam.Block{{Type: seam.BlockText, Text: "Judge."}}}}, Answer: []byte(`{"type":"object"}`)}
	raw, err := buildBody(m, req, false)
	if err != nil || !strings.Contains(string(raw), `"response_format":{"type":"json_schema","json_schema":{"name":"answer","schema":{"type":"object"},"strict":true}}`) {
		t.Errorf("sent %s: %v", raw, err)
	}
	req.Answer = nil
	if raw, _ := buildBody(m, req, false); strings.Contains(string(raw), "response_format") {
		t.Errorf("a free reply was sent %s", raw)
	}
}
