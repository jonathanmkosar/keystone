package hooks

import (
	"context"
	"encoding/json"
	"errors"
	"go/parser"
	"go/token"
	"strings"
	"testing"
	"time"

	"keystone/internal/secrets"
	"keystone/internal/tenant"
)

var limits = Limits{Most: 2, SayMaxChars: 100}

func at(clock string) time.Time {
	x, err := time.Parse("15:04", clock)
	if err != nil {
		panic(err)
	}
	return x
}

// What a rule is about: the tool, the words and the hour.
func TestWhatARuleIsAbout(t *testing.T) {
	mail := Rule{Moment: Before, Tool: "gmail_*", Words: []string{"harbour@example.test", "tide  table"}, From: "21:00", To: "07:00", Does: Stop}
	call := func(tool, input, clock string) Call {
		return Call{Tool: tool, Input: json.RawMessage(input), At: at(clock)}
	}
	for name, c := range map[string]struct {
		call Call
		want bool
	}{
		"the address, at night":                    {call("gmail_send", `{"to":"Harbour@Example.test"}`, "22:15"), true},
		"written with an escape":                   {call("gmail_send", `{"to":"harbour\u0040example.test"}`, "06:59"), true},
		"in a list inside":                         {call("gmail_draft", `{"to":[{"a":"harbour@example.test"}]}`, "21:00"), true},
		"the other words, over a line":             {call("gmail_send", `{"body":"the tide\n table"}`, "23:00"), true},
		"with a character no one can see":          {call("gmail_send", "{\"to\":\"harbour\u200b@example.test\"}", "23:00"), true},
		"by day":                                   {call("gmail_send", `{"to":"harbour@example.test"}`, "07:00"), false},
		"another address":                          {call("gmail_send", `{"to":"other@example.test"}`, "22:15"), false},
		"another tool":                             {call("web_fetch", `{"url":"harbour@example.test"}`, "22:15"), false},
		"input that is no JSON is read as it came": {call("gmail_send", `harbour@example.test`, "22:15"), true},
	} {
		if got := mail.Matches(Before, c.call); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	if mail.Matches(After, call("gmail_send", `{"to":"harbour@example.test"}`, "22:15")) {
		t.Error("a hook before a call is about one after it")
	}
	day := Rule{Moment: After, Tool: "*", Words: []string{"closed"}, From: "09:00", To: "17:00", Does: Note, Say: "x"}
	c := call("web_fetch", `{}`, "12:00")
	c.Result = "The harbour is CLOSED."
	if !day.Matches(After, c) {
		t.Error("the words of a result are not looked at after the call")
	}
	c.At = at("17:00")
	if day.Matches(After, c) {
		t.Error("its hours have ended")
	}
	for _, g := range []struct {
		pattern, name string
		want          bool
	}{{"*", "a", true}, {"a", "a", true}, {"a", "ab", false}, {"a*c", "abc", true}, {"a*c", "ac", true}, {"a*c", "acd", false}, {"*send*", "gmail_send", true}, {"a*a", "a", false}} {
		if glob(g.pattern, g.name) != g.want {
			t.Errorf("%s is about %s: want %v", g.pattern, g.name, g.want)
		}
	}
}

func TestWhatCannotBeKept(t *testing.T) {
	good := Rule{Name: "a", Moment: Before, Tool: "x", Does: Stop}
	for name, change := range map[string]func(*Rule){
		"no name":            func(r *Rule) { r.Name = " " },
		"another moment":     func(r *Rule) { r.Moment = "during" },
		"allowing":           func(r *Rule) { r.Does = "allow" },
		"a stop after":       func(r *Rule) { r.Moment = After },
		"a note of nothing":  func(r *Rule) { r.Does = Note },
		"no tool":            func(r *Rule) { r.Tool = "" },
		"a tool of two":      func(r *Rule) { r.Tool = "a b" },
		"one time":           func(r *Rule) { r.From = "21:00" },
		"a time that is not": func(r *Rule) { r.From, r.To = "25:00", "07:00" },
		"the same time":      func(r *Rule) { r.From, r.To = "7:00", "07:00" },
	} {
		r := good
		change(&r)
		if _, err := Clean(r, limits); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	r := good
	r.From, r.To, r.Words = "9:05", "21:00", []string{" a \n b ", ""}
	got, err := Clean(r, limits)
	if err != nil || got.From != "09:05" || len(got.Words) != 1 || got.Words[0] != "a b" {
		t.Errorf("cleaned to %+v, %v", got, err)
	}
	if s := got.Sentence(); s != "Stops x when it holds “a b”, from 09:05 to 21:00." {
		t.Error(s)
	}
}

// A hook can never allow a call: the package reaches nothing of the
// approval rule, so it has no approval to give.
func TestAHookHasNoApprovalToGive(t *testing.T) {
	files, err := parser.ParseDir(token.NewFileSet(), ".", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range files {
		for name, f := range p.Files {
			for _, i := range f.Imports {
				if strings.Contains(i.Path.Value, "keystone/internal/tools") || strings.Contains(i.Path.Value, "keystone/internal/turn") {
					t.Errorf("%s imports %s", name, i.Path.Value)
				}
			}
		}
	}
}

func TestAHookIsItsOwnersAlone(t *testing.T) {
	ctx := context.Background()
	in, err := tenant.OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	var s [2]*tenant.Store
	for i, name := range []string{"Hook Person One", "Hook Person Two"} {
		p, err := in.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if s[i], err = in.Store(p.ID); err != nil {
			t.Fatal(err)
		}
		defer s[i].Close()
	}
	h, err := Add(ctx, s[0], limits, Rule{Name: "Night", Moment: Before, Tool: "*", Words: []string{"a", "b"}, Does: Stop}, ByPerson)
	if err != nil || !h.On || len(h.Words) != 2 {
		t.Fatalf("kept as %+v, %v", h, err)
	}
	if _, err := Add(ctx, s[0], limits, Rule{Name: "night", Moment: Before, Tool: "*", Does: Stop}, ByPerson); !errors.Is(err, ErrInvalid) {
		t.Errorf("a second hook of the name: %v", err)
	}
	if on, err := On(ctx, s[1]); err != nil || len(on) != 0 {
		t.Errorf("the second person has %v, %v", on, err)
	}
	if _, err := Switch(ctx, s[1], h.ID, false); !errors.Is(err, ErrNotFound) {
		t.Errorf("the second person switched it: %v", err)
	}
	if err := Remove(ctx, s[1], h.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("the second person removed it: %v", err)
	}
	if h, err = Switch(ctx, s[0], h.ID, false); err != nil || h.On {
		t.Errorf("switched off: %+v, %v", h, err)
	}
	if on, err := On(ctx, s[0]); err != nil || len(on) != 0 {
		t.Errorf("off, it is still asked: %v, %v", on, err)
	}
	if err := Remove(ctx, s[0], h.ID); err != nil {
		t.Error(err)
	}
}
