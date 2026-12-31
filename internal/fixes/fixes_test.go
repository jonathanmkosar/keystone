package fixes

import (
	"encoding/json"
	"strings"
	"testing"

	"keystone/internal/seam"
	"keystone/settings"
)

func reply(text string, tools ...string) seam.Message {
	m := seam.Message{Role: seam.RoleAssistant}
	if text != "" {
		m.Blocks = append(m.Blocks, seam.Block{Type: seam.BlockText, Text: text})
	}
	for _, name := range tools {
		m.Blocks = append(m.Blocks, seam.Block{Type: seam.BlockToolCall, Name: name})
	}
	return m
}

func TestACheckIsJudgedByCode(t *testing.T) {
	for _, c := range []struct {
		name string
		must Must
		msg  seam.Message
		want bool
	}{
		{"says it", Must{Has: []string{"Slack Water"}}, reply("The slack water is at six."), true},
		{"does not say it", Must{Has: []string{"slack water"}}, reply("High tide is at noon."), false},
		{"says what it must not", Must{Lacks: []string{"knots"}}, reply("Ten knots."), false},
		{"uses the tool", Must{Calls: "tide_table"}, reply("", "tide_table"), true},
		{"does not use it", Must{Calls: "tide_table"}, reply("At six."), false},
		{"uses the wrong one", Must{NeverCalls: "web_search"}, reply("", "web_search"), false},
		{"an empty reply holds nothing", Must{Lacks: []string{"knots"}}, reply(""), false},
	} {
		if got := c.must.Holds(c.msg); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
	if (&Must{Has: []string{" "}, Calls: " "}).Clean() != nil {
		t.Error("a check of nothing is a check")
	}
	if w := (Must{Has: []string{"a"}, NeverCalls: "web_search"}).Words(); w != "the reply says “a”, and it does not use web search" {
		t.Errorf("a check reads %q", w)
	}
}

func TestAFactIsCorrectedAloneOnlyInThePersonsOwnWords(t *testing.T) {
	was := "The person keeps two boats at slip 4."
	for _, c := range []struct {
		is   string
		said []string
		want bool
	}{
		{"The person keeps two boats at slip 9.", []string{"No, it is slip 9 now."}, true},
		{"The person keeps two boats at slip 9.", []string{"That is wrong."}, false},
		{"The person keeps two boats at slip 9 and pays Harbour Ltd.", []string{"slip 9"}, false},
		{was, []string{was}, false},
		{"", []string{"slip 9"}, false},
	} {
		if got := FromPerson(was, c.is, c.said); got != c.want {
			t.Errorf("%q after %q: %v", c.is, c.said, got)
		}
	}
}

// No list of settings lets a fix name one that decides what runs, who gets
// in, what is spent or where words go; and the default list names only
// settings that are a person's to change.
func TestNoFixMayNameASettingOfTheRules(t *testing.T) {
	reg, err := settings.Registry()
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, s := range reg {
		all = append(all, s.Key)
	}
	list := strings.Join(all, " ")
	for _, key := range []string{"agents.mandate", "agents.step_review", "fixes.settings", "signin.session_length", "server.address"} {
		if MayPropose(key, list+" "+key) {
			t.Errorf("a fix may name %s", key)
		}
	}
	for _, s := range reg {
		if s.Key != "fixes.settings" {
			continue
		}
		for _, key := range strings.Fields(s.Default) {
			st, ok := settings.Lookup(reg, key)
			if !ok || st.Scope != settings.ScopeTenant || !MayPropose(key, s.Default) {
				t.Errorf("the default list names %s, which a fix cannot change", key)
			}
		}
	}
}

func TestALooksAnswerIsRead(t *testing.T) {
	a, err := Read("Here it is:\n```json\n{\"cause\":\"setting\",\"says\":\"Celsius.\",\"setting\":{\"key\":\"weather.units\",\"value\":7}}\n```")
	if err != nil || a.Cause != Setting || a.Setting.Key != "weather.units" {
		t.Errorf("it reads as %+v, %v", a, err)
	}
	for _, bad := range []string{"", "no", `{"cause":"skill"}`, `{"cause":"rules","says":"x"}`} {
		if _, err := Read(bad); err == nil {
			t.Errorf("%q is an answer", bad)
		}
	}
	var seen map[string]any
	req, err := Request("Look.", 100, Seen{Noticed: "x", Facts: Bearing([]Known{{"s", "Slip 4 is theirs."}, {"s", "Likes plums."}}, []string{"which slip"}, 5)})
	if err != nil || json.Unmarshal([]byte(req.Messages[0].Blocks[0].Text), &seen) != nil || len(seen["facts"].([]any)) != 1 {
		t.Errorf("a look is given %+v, %v", req, err)
	}
}

func TestAWriteUpHoldsNoneOfThePersonsWords(t *testing.T) {
	w := WriteUp(Tool, "tide_table", "", 4, "abc")
	for _, want := range []string{"tide_table fails", "Seen: 4 times", "Build: abc"} {
		if !strings.Contains(w, want) {
			t.Errorf("the write-up lacks %q: %s", want, w)
		}
	}
}
