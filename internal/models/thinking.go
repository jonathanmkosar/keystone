package models

import (
	"fmt"
	"slices"
	"strings"
)

// Thinking levels (P10-17). An entry may list the levels of thinking its
// model takes, and a person picks one of them for a chat. The names are the
// seam's five efforts with off below them: off asks for no thinking at all.
// An entry lists any of them, so a model that takes low, medium and xhigh
// lists exactly those. An entry that lists none takes a default by adapter,
// which the caller reads from settings and passes in, since this package
// reads no setting. docs/architecture/models.md, "Thinking levels".

// The thinking levels, lowest first.
const (
	LevelOff    = "off"
	LevelLow    = "low"
	LevelMedium = "medium"
	LevelHigh   = "high"
	LevelXHigh  = "xhigh"
	LevelMax    = "max"
)

// ThinkingLevels returns every level an entry may list, lowest first.
func ThinkingLevels() []string {
	return []string{LevelOff, LevelLow, LevelMedium, LevelHigh, LevelXHigh, LevelMax}
}

// levelRank is a level's place among ThinkingLevels, or -1.
func levelRank(level string) int {
	return slices.Index(ThinkingLevels(), level)
}

// fakeLevels are what the fake provider's entries take: test data, so the
// test tenant's chats show the control. The fake provider ignores them.
var fakeLevels = []string{LevelOff, LevelLow, LevelMedium, LevelHigh}

// checkLevels checks a list of levels: each known, none twice, and not off
// alone, which is a model that does not think. what names the list.
func checkLevels(what string, levels []string) error {
	for i, l := range levels {
		if levelRank(l) < 0 {
			return fmt.Errorf("%s: the level %q is not one of %s", what, short(l), strings.Join(ThinkingLevels(), ", "))
		}
		if slices.Contains(levels[:i], l) {
			return fmt.Errorf("%s: the level %s is listed twice", what, l)
		}
	}
	if len(levels) == 1 && levels[0] == LevelOff {
		return fmt.Errorf("%s lists off alone: a model that does not think lists no levels and has no thinking capability", what)
	}
	return nil
}

// checkThinkingLevels checks an entry's own list. An entry with no
// thinking capability lists none.
func checkThinkingLevels(m Model) error {
	if len(m.ThinkingLevels) == 0 {
		return nil
	}
	if !m.Has(CapThinking) {
		return fmt.Errorf("thinking_levels are for a model with the thinking capability: list thinking, or remove the levels")
	}
	return checkLevels("thinking_levels", m.ThinkingLevels)
}

// sortLevels returns the levels lowest first, or nil for none.
func sortLevels(levels []string) []string {
	var out []string
	for _, l := range ThinkingLevels() {
		if slices.Contains(levels, l) {
			out = append(out, l)
		}
	}
	return out
}

// ParseLevels reads a list of levels separated by commas, as a setting
// holds it, and returns it lowest first. Empty is none.
func ParseLevels(list string) ([]string, error) {
	var levels []string
	for _, l := range strings.Split(list, ",") {
		if l = strings.TrimSpace(l); l != "" {
			levels = append(levels, l)
		}
	}
	if err := checkLevels("the list", levels); err != nil {
		return nil, err
	}
	return sortLevels(levels), nil
}

// LevelDefaults are the levels an entry that lists none takes, by adapter.
// The caller reads them from the settings models.thinking_levels_*.
type LevelDefaults struct {
	// Anthropic is for an Anthropic model that takes a thinking budget, and
	// AnthropicEffort for one in EffortModels, which takes the API's effort.
	Anthropic, AnthropicEffort []string
	// EffortModels is anthropic.effort_models: provider model names, a name
	// ending in * matching by its start.
	EffortModels []string
	// Responses is for a Responses model. Off is never taken from it: such
	// a model reasons unless sent the effort none, which only an entry that
	// lists off is sent.
	Responses []string
}

// The settings LevelDefaults are read from. This package reads none of
// them: the caller passes their values to DefaultsFrom.
const (
	SettingLevelsAnthropic       = "models.thinking_levels_anthropic"
	SettingLevelsAnthropicEffort = "models.thinking_levels_anthropic_effort"
	SettingLevelsResponses       = "models.thinking_levels_responses"
	SettingEffortModels          = "anthropic.effort_models"
)

// DefaultsFrom builds the defaults from the values of the settings above.
// get returns a setting's value in force. A list that does not read is an
// error that names its setting.
func DefaultsFrom(get func(key string) string) (LevelDefaults, error) {
	var d LevelDefaults
	var problems []string
	read := func(key string) []string {
		l, err := ParseLevels(get(key))
		if err != nil {
			problems = append(problems, key+": "+err.Error())
		}
		return l
	}
	d.Anthropic = read(SettingLevelsAnthropic)
	d.AnthropicEffort = read(SettingLevelsAnthropicEffort)
	d.Responses = read(SettingLevelsResponses)
	for _, name := range strings.Split(get(SettingEffortModels), ",") {
		if name = strings.TrimSpace(name); name != "" {
			d.EffortModels = append(d.EffortModels, name)
		}
	}
	if len(problems) > 0 {
		return LevelDefaults{}, fmt.Errorf("the default thinking levels do not read: %s", strings.Join(problems, "; "))
	}
	return d, nil
}

// LevelsFor returns the levels a person may choose for a model, lowest
// first: its entry's own, or its adapter's default. None for a model with
// no thinking capability, or one whose levels are not known, as a Chat
// Completions model's are not until its entry lists them: endpoints of that
// kind differ in the levels they take.
func LevelsFor(m Model, d LevelDefaults) []string {
	if !m.Has(CapThinking) {
		return nil
	}
	var levels []string
	switch {
	case len(m.ThinkingLevels) > 0:
		levels = m.ThinkingLevels
	case m.Adapter == AdapterAnthropic && matchesName(d.EffortModels, m.ProviderModel):
		levels = d.AnthropicEffort
	case m.Adapter == AdapterAnthropic:
		levels = d.Anthropic
	case m.Adapter == AdapterResponses:
		levels = slices.DeleteFunc(slices.Clone(d.Responses), func(l string) bool { return l == LevelOff })
	case m.Adapter == AdapterFake:
		levels = fakeLevels
	}
	return sortLevels(levels)
}

// NearestLevel returns the level of levels nearest to want: want itself
// when the model takes it. Off goes to off, or else to the lowest level. A
// level goes to the nearest level that thinks, the lower one on a tie, and
// never to off while the model takes a level that thinks. Empty when levels
// is empty or want is not a level.
func NearestLevel(levels []string, want string) string {
	r := levelRank(want)
	if len(levels) == 0 || r < 0 {
		return ""
	}
	if slices.Contains(levels, want) {
		return want
	}
	if want == LevelOff {
		return levels[0]
	}
	best, gap := "", 0
	for _, l := range levels {
		if l == LevelOff {
			continue
		}
		g := levelRank(l) - r
		if g < 0 {
			g = -g
		}
		if best == "" || g < gap || (g == gap && levelRank(l) < levelRank(best)) {
			best, gap = l, g
		}
	}
	if best == "" {
		return LevelOff
	}
	return best
}

// Takes returns the level an adapter sends this entry for a request's
// effort: the effort itself, moved to the nearest level the entry lists
// when it lists its own. An adapter calls it, so a model is never sent a
// level its entry does not list, whoever built the request.
func (m Model) Takes(effort string) string {
	if len(m.ThinkingLevels) == 0 || effort == "" {
		return effort
	}
	if l := NearestLevel(m.ThinkingLevels, effort); l != "" && l != LevelOff {
		return l
	}
	return effort
}

// ListsOff reports whether the entry's own list holds off: its adapter is
// told to send the provider's word for no thinking when thinking is off.
func (m Model) ListsOff() bool {
	return slices.Contains(m.ThinkingLevels, LevelOff)
}

// matchesName reports whether name is in the list. An entry ending in *
// matches every name that starts with what comes before it, as the
// Anthropic adapter matches anthropic.effort_models.
func matchesName(list []string, name string) bool {
	for _, entry := range list {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if start, ok := strings.CutSuffix(entry, "*"); ok {
			if strings.HasPrefix(name, start) {
				return true
			}
		} else if entry == name {
			return true
		}
	}
	return false
}
