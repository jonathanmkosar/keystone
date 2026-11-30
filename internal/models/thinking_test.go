package models

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// thinker is an invented local Chat Completions entry that thinks.
func thinker(levels ...string) Model {
	return Model{
		Name: "harbour-thinker", Label: "Harbour thinker", Adapter: AdapterChatCompletions,
		Endpoint: "http://harbour.lan:11434/v1", ProviderModel: "thinker-27b",
		ContextWindow: 32000, OutputLimit: 8000, Class: ClassLocal,
		Capabilities:   []Capability{CapTools, CapThinking},
		ThinkingLevels: levels,
	}
}

func TestAnEntryMayListAnySubsetOfLevels(t *testing.T) {
	m := thinker("xhigh", "off", "low", "medium")
	raw, err := Encode(m)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"off", "low", "medium", "xhigh"}; !slices.Equal(back.ThinkingLevels, want) {
		t.Errorf("the levels are kept as %v, want %v, lowest first", back.ThinkingLevels, want)
	}
	if strings.Contains(string(mustEncode(t, thinker())), "thinking_levels") {
		t.Error("an entry with no levels stores the field")
	}
}

func mustEncode(t *testing.T, m Model) []byte {
	t.Helper()
	raw, err := Encode(m)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestALevelListThatIsNotValidIsRefused(t *testing.T) {
	noThinking := thinker("low", "high")
	noThinking.Capabilities = []Capability{CapTools}
	for name, c := range map[string]struct {
		m    Model
		says string
	}{
		"unknown":     {thinker("low", "extreme"), "is not one of"},
		"twice":       {thinker("low", "low"), "listed twice"},
		"off alone":   {thinker("off"), "off alone"},
		"no thinking": {noThinking, "thinking capability"},
	} {
		err := Check(c.m)
		if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: got %v, want a refusal saying %q", name, err, c.says)
		}
	}
}

func defaults(t *testing.T) LevelDefaults {
	t.Helper()
	parse := func(s string) []string {
		l, err := ParseLevels(s)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	return LevelDefaults{
		Anthropic:       parse("off,low,medium,high"),
		AnthropicEffort: parse("off,low,medium,high,xhigh,max"),
		EffortModels:    []string{"example-effort-*"},
		Responses:       parse("off,low,medium,high"), // off is never taken from it
	}
}

func TestLevelsComeFromTheEntryOrItsAdapter(t *testing.T) {
	d := defaults(t)
	hosted := func(adapter, provider string) Model {
		return Model{Name: "x", Adapter: adapter, ProviderModel: provider, Capabilities: []Capability{CapThinking}}
	}
	for name, c := range map[string]struct {
		m    Model
		want []string
	}{
		"the entry's own":             {thinker("off", "low", "medium", "xhigh"), []string{"off", "low", "medium", "xhigh"}},
		"chat completions, no list":   {thinker(), nil},
		"anthropic, effort model":     {hosted(AdapterAnthropic, "example-effort-2"), []string{"off", "low", "medium", "high", "xhigh", "max"}},
		"anthropic, budget model":     {hosted(AdapterAnthropic, "example-budget-1"), []string{"off", "low", "medium", "high"}},
		"responses":                   {hosted(AdapterResponses, "example-reasoner"), []string{"low", "medium", "high"}},
		"fake":                        {hosted(AdapterFake, ""), fakeLevels},
		"no thinking, whatever lists": {Model{Adapter: AdapterAnthropic, ThinkingLevels: []string{"low"}}, nil},
	} {
		if got := LevelsFor(c.m, d); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

func TestAChoiceGoesToTheNearestLevelTheModelTakes(t *testing.T) {
	qwen := []string{"off", "low", "medium", "xhigh"}
	graded := []string{"low", "medium", "high"}
	binary := []string{"off", "high"}
	for _, c := range []struct {
		levels     []string
		want, gets string
	}{
		{qwen, "medium", "medium"},
		{qwen, "high", "medium"}, // a tie between medium and xhigh goes to the lower
		{qwen, "max", "xhigh"},
		{qwen, "off", "off"},
		{graded, "off", "low"}, // no off: the lowest
		{graded, "xhigh", "high"},
		{binary, "low", "high"}, // a level that thinks never goes to off
		{binary, "off", "off"},
		{nil, "low", ""},
		{graded, "extreme", ""},
	} {
		if got := NearestLevel(c.levels, c.want); got != c.gets {
			t.Errorf("%v, %s: got %q, want %q", c.levels, c.want, got, c.gets)
		}
	}
}

func TestParseLevelsChecksASetting(t *testing.T) {
	if got, err := ParseLevels(" high, low ,,"); err != nil || !slices.Equal(got, []string{"low", "high"}) {
		t.Errorf("got %v, %v", got, err)
	}
	if got, err := ParseLevels(""); err != nil || got != nil {
		t.Errorf("empty: got %v, %v", got, err)
	}
	if _, err := ParseLevels("low,loud"); err == nil {
		t.Error("an unknown level was read")
	}
}
