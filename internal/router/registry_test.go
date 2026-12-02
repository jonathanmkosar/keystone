package router

import (
	"strings"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/budget"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/settings"
)

// The package itself imports neither the settings nor the budget (fixed
// rule 3); its tests may, to hold it to them.

// The router's settings are in the registry with the spec's names, types,
// defaults and scopes, and Load reads the defaults.
func TestTheSettingsAreTheSpecs(t *testing.T) {
	reg, err := settings.Registry()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][3]string{
		KeyLadder:          {"string", "", "tenant-admin"},
		KeyDecisionModel:   {"string", "", "tenant-admin"},
		KeyStepNotes:       {"string", "", "tenant-admin"},
		KeyMinConfidence:   {"float", "0.6", "install"},
		KeyVerdictTimeout:  {"duration", "2s", "install"},
		KeyVerdictMaxChars: {"int", "8000", "install"},
		KeyDefaultEffort:   {"string", "medium", "install"},
		KeyMaxEffort:       {"string", "high", "install"},
		KeyLocalDownFor:    {"duration", "2m", "install"},
		// The tier question (P14-09), with the measured wording.
		KeyVerdictQuestion:  {"string", "tiers", "install"},
		KeyTierInstructions: {"string", measuredInstructions, "install"},
		KeyTierLevel0:       {"string", measuredLevels[0], "install"},
		KeyTierLevel1:       {"string", measuredLevels[1], "install"},
		KeyTierLevel2:       {"string", measuredLevels[2], "install"},
		KeyTierLevel3:       {"string", measuredLevels[3], "install"},
		KeyTierQuantile:     {"float", "0.7", "install"},
		KeyTierSteps:        {"string", "", "tenant-admin"},
		KeyVerdictHeadChars: {"int", "2800", "install"},
		KeyVerdictTailChars: {"int", "1200", "install"},
	}
	if len(Keys()) != len(want) {
		t.Errorf("Keys has %d keys, want %d", len(Keys()), len(want))
	}
	for _, key := range Keys() {
		st, ok := settings.Lookup(reg, key)
		w := want[key]
		if !ok || st.Type != w[0] || st.Default != w[1] || string(st.Scope) != w[2] || st.Lane != "models" {
			t.Errorf("%s is %+v, want %s, default %q, %s, in models", key, st, w[0], w[1], w[2])
		}
	}
	s, err := Load(func(key string) (string, bool) {
		st, ok := settings.Lookup(reg, key)
		return st.Default, ok
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Ladder) != 0 || s.DecisionModel != "" || s.DefaultEffort != seam.EffortMedium || s.MaxEffort != seam.EffortHigh ||
		s.VerdictQuestion != QuestionTiers || s.TierSteps != nil || s.TierQuantile != 0.7 {
		t.Errorf("the defaults load as %+v", s)
	}
	// The question the defaults ask is the measured one, word for word.
	q := tierQuestion(s)
	if q.Instructions != measuredInstructions || len(q.Options) != Tiers {
		t.Fatalf("the tier question is %+v", q)
	}
	for i, o := range q.Options {
		if o.Description != measuredLevels[i] {
			t.Errorf("level %d is %q, want the measured %q", i, o.Description, measuredLevels[i])
		}
	}
	for _, key := range append([]string{KeyTierInstructions, KeyTierQuantile}, tierLevelKeys[:]...) {
		st, _ := settings.Lookup(reg, key)
		if !strings.Contains(st.Description, "measure") {
			t.Errorf("%s's description does not say the default is the measured one: %q", key, st.Description)
		}
	}
}

// The wording the owner measured on his decision model (P14-09): 85% exact
// tier on 120 tasks, no cloud task kept local.
const measuredInstructions = "The state is a task that an agent harness wants an AI model to carry out. Which is the weakest tier of model that can complete this task correctly and reliably? Judge how hard the task is, not how long its text is."

var measuredLevels = [Tiers]string{
	"Tier 0, small local model: a simple lookup, extraction, classification, reformatting, short rewrite, basic arithmetic or a trivial code snippet. Little reasoning and low stakes, even when the input text is long.",
	"Tier 1, fast cloud model: routine work with a few reasoning steps, such as a single-file code change or a small function with edge cases, a multi-step calculation, or a summary that needs some judgement.",
	"Tier 2, strong cloud model: demanding work, such as designing or changing code across several files, finding a root cause from logs, a non-trivial algorithm, or analysis that has to weigh several constraints.",
	"Tier 3, most capable cloud model: long-horizon planning, open-ended architecture or research, or high-stakes legal, medical, financial or security analysis where a subtle mistake is costly, even when the request is short.",
}

// fitsWindow is the budget's own check on the same numbers.
func TestTheWindowIsTheBudgets(t *testing.T) {
	for _, m := range usable {
		for _, tokens := range []int{0, 1, 4000, 28672, 28673, 32000, 190000, 191808, 191809, 999999} {
			for _, reply := range []int{0, 1, 768, 4096, 8192, 100000} {
				_, err := budget.Measure(m, seam.Request{MaxOutputTokens: reply}, budget.Count{Tokens: tokens})
				if got := fitsWindow(m, Facts{Tokens: tokens, ReplyTokens: reply}); got != (err == nil) {
					t.Errorf("%s, %d tokens, reply %d: the router says fits %v and the budget says %v", m.Name, tokens, reply, got, err)
				}
			}
		}
	}
}
