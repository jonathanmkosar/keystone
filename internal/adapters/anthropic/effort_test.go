package anthropic

import (
	"encoding/json"
	"strings"
	"testing"

	"keystone/internal/models"
	"keystone/internal/seam"
)

// The recorded exchanges in fixtures/anthropic/effort.json show each effort
// on the wire. These check what a recording cannot: the token count's body,
// and the options the adapter refuses.

func TestATokenCountCarriesNoEffort(t *testing.T) {
	opts := testOptions()
	opts.EffortModels = []string{"example-large-*"}
	p, err := New(testEntry("http://127.0.0.1:1"), testKey, opts)
	if err != nil {
		t.Fatal(err)
	}
	req := textRequest("Plan three dinners for the week.")
	req.Effort = seam.EffortHigh
	for _, stream := range []bool{true, false} {
		raw, err := p.body(req, stream)
		if err != nil {
			t.Fatal(err)
		}
		var body struct {
			OutputConfig *struct {
				Effort string `json:"effort"`
			} `json:"output_config"`
			Thinking *wireThinking `json:"thinking"`
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatal(err)
		}
		switch {
		case stream && (body.OutputConfig == nil || body.OutputConfig.Effort != "high"):
			t.Errorf("the call does not carry the effort: %s", raw)
		case !stream && body.OutputConfig != nil:
			t.Errorf("the token count carries the effort, which does not change the input: %s", raw)
		case body.Thinking == nil || body.Thinking.Type != "adaptive":
			t.Errorf("the thinking is not the same in the call and the count: %s", raw)
		}
	}
}

func TestANegativeEffortBudgetIsRefused(t *testing.T) {
	for _, set := range []func(*Options){
		func(o *Options) { o.EffortBudgetLow = -1 },
		func(o *Options) { o.EffortBudgetMedium = -1 },
		func(o *Options) { o.EffortBudgetHigh = -1 },
	} {
		opts := testOptions()
		set(&opts)
		if _, err := New(testEntry("http://127.0.0.1:1"), testKey, opts); err == nil {
			t.Errorf("options with a negative budget were taken: %+v", opts)
		}
	}
}

// A budget under the least the API takes asks for no thinking, as a
// thinking_tokens under it does, and the effort still goes to a model
// that takes it.
func TestABudgetTooSmallToSendAsksForNoThinking(t *testing.T) {
	opts := testOptions()
	opts.EffortBudgetLow = 500
	opts.BudgetThinkingModels = []string{"example-large-*"}
	entry := testEntry("http://127.0.0.1:1")
	entry.Capabilities = []models.Capability{models.CapThinking}
	p, err := New(entry, testKey, opts)
	if err != nil {
		t.Fatal(err)
	}
	req := textRequest("Plan three dinners for the week.")
	req.Effort = seam.EffortLow
	raw, err := p.body(req, true)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	if _, ok := body["thinking"]; ok {
		t.Errorf("a budget of 500 asked for thinking: %s", raw)
	}
	if _, ok := body["output_config"]; ok {
		t.Errorf("a model that takes no effort was sent one: %s", raw)
	}
}

// A current model cannot be told not to think. Asked not to, it is told to
// think as little as it does (decision 1092).
func TestAModelToldNotToThinkIsAskedForLowEffort(t *testing.T) {
	opts := testOptions()
	opts.EffortModels = []string{"example-large-*"}
	p, err := New(testEntry("http://127.0.0.1:1"), testKey, opts)
	if err != nil {
		t.Fatal(err)
	}
	req := textRequest("Is this step part of the work?")
	req.NoThinking = true
	for stream, want := range map[bool]bool{true: true, false: false} {
		raw, err := p.body(req, stream)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(string(raw), `"output_config":{"effort":"low"}`); got != want || strings.Contains(string(raw), `"thinking"`) {
			t.Errorf("stream %v sent %s", stream, raw)
		}
	}
	opts.EffortModels = nil
	if p, err = New(testEntry("http://127.0.0.1:1"), testKey, opts); err != nil {
		t.Fatal(err)
	}
	if raw, _ := p.body(req, true); strings.Contains(string(raw), "output_config") {
		t.Errorf("a model that takes no effort was sent %s", raw)
	}
}

// A reply held to a schema (decision 1093): the schema goes beside the
// effort, and never on a token count.
func TestAnAnswersSchemaIsSentBesideTheEffort(t *testing.T) {
	opts := testOptions()
	opts.EffortModels = []string{"example-large-*"}
	p, err := New(testEntry("http://127.0.0.1:1"), testKey, opts)
	if err != nil {
		t.Fatal(err)
	}
	req := textRequest("Is this step part of the work?")
	req.NoThinking, req.Answer = true, []byte(`{"type":"object"}`)
	raw, err := p.body(req, true)
	if err != nil || !strings.Contains(string(raw), `"output_config":{"effort":"low","format":{"type":"json_schema","schema":{"type":"object"}}}`) {
		t.Errorf("sent %s: %v", raw, err)
	}
	if raw, _ := p.body(req, false); strings.Contains(string(raw), "output_config") {
		t.Errorf("a token count was sent %s", raw)
	}
	req.Answer = []byte(`"text"`)
	if _, err := p.body(req, true); err == nil {
		t.Error("a schema that is not an object was sent")
	}
}
