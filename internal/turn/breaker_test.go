package turn

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"keystone/internal/problems"
	"keystone/internal/seam"
	"keystone/internal/tools"
)

// gave is a call and its result, as the breaker is told of them.
func gave(name, input, text string, status tools.Status) (tools.Call, tools.Result) {
	return tools.Call{Name: name, Input: json.RawMessage(input)}, tools.Result{Status: status, Block: seam.Block{
		Type: seam.BlockToolResult, IsError: status != tools.StatusOK, Content: []seam.Block{{Type: seam.BlockText, Text: text}}}}
}

func TestABreakerTripsOnlyOnARunThatGoesInCircles(t *testing.T) {
	type one struct {
		step              int
		name, input, text string
		status            tools.Status
	}
	ok, bad, no := tools.StatusOK, tools.StatusError, tools.StatusRefused
	for name, c := range map[string]struct {
		calls []one
		trips int // the call it trips at, from 1; 0 is never
		loop  bool
	}{
		"the same call and result":          {[]one{{1, "a", `{"x":1,"y":2}`, "r", ok}, {2, "a", `{ "y":2, "x":1 }`, "r", ok}, {3, "a", `{"x":1,"y":2}`, "r", ok}}, 3, true},
		"the same failure":                  {[]one{{1, "a", `{}`, "r", bad}, {2, "a", `{}`, "r", bad}}, 2, true},
		"two calls in turn":                 {[]one{{1, "a", `{}`, "r", ok}, {2, "b", `{}`, "r", ok}, {3, "a", `{}`, "r", ok}, {4, "b", `{}`, "r", ok}, {5, "a", `{}`, "r", ok}, {6, "b", `{}`, "r", ok}}, 6, true},
		"another result each time":          {[]one{{1, "a", `{}`, "1", ok}, {2, "a", `{}`, "2", ok}, {3, "a", `{}`, "3", ok}, {4, "a", `{}`, "4", ok}}, 0, false},
		"another input each time":           {[]one{{1, "a", `{"n":1}`, "r", ok}, {2, "a", `{"n":2}`, "r", ok}, {3, "a", `{"n":3}`, "r", ok}}, 0, false},
		"a failure with an edit in between": {[]one{{1, "test", `{}`, "red", bad}, {2, "edit", `{"n":1}`, "ok", ok}, {3, "test", `{}`, "red", bad}, {4, "edit", `{"n":2}`, "ok", ok}, {5, "test", `{}`, "red", bad}}, 0, false},
		"refused in three steps":            {[]one{{1, "a", `{}`, "", no}, {2, "b", `{}`, "", no}, {3, "c", `{}`, "", no}}, 3, false},
		"three refused in one step":         {[]one{{1, "a", `{}`, "", no}, {1, "b", `{}`, "", no}, {1, "c", `{}`, "", no}}, 0, false},
		"a refusal, then one that ran":      {[]one{{1, "a", `{}`, "", no}, {2, "b", `{}`, "", no}, {3, "c", `{}`, "r", ok}, {4, "a", `{}`, "", no}}, 0, false},
	} {
		b, at, looped := newBreaker(Breakers{SameResult: 3, SameError: 2, Refusals: 3}), 0, false
		for i, o := range c.calls {
			call, res := gave(o.name, o.input, o.text, o.status)
			if why, l := b.saw(o.step, call, res); why != "" {
				at, looped = i+1, l
			}
		}
		if at != c.trips || looped != c.loop {
			t.Errorf("%s: tripped at call %d (a loop: %v), want %d (%v)", name, at, looped, c.trips, c.loop)
		}
	}

	off := newBreaker(Breakers{})
	for i := 1; i < 50; i++ {
		for _, status := range []tools.Status{ok, bad, no} {
			call, res := gave("a", `{}`, "r", status)
			if why, _ := off.saw(i, call, res); why != "" {
				t.Fatalf("with every limit at 0 it stopped a run: %s", why)
			}
		}
	}

	heard := newBreaker(Breakers{SameResult: 2})
	call, res := gave("a", `{}`, "r", ok)
	heard.saw(1, call, res)
	heard.heard()
	if why, _ := heard.saw(2, call, res); why != "" {
		t.Errorf("it counts from before the person said something: %s", why)
	}
}

// The model is told with the result that tripped it. One that calls a tool
// all the same has none run, and the turn ends with a note and leaves a row
// on the person's problems list.
func TestARunThatGoesInCirclesIsToldAndThenEnded(t *testing.T) {
	g := newRig(t)
	var ran atomic.Int32
	look := counting("look_at_tide", true, &ran, func(context.Context) (string, error) { return "", errors.New("the tide table is shut") })
	script := strings.NewReplacer(`{"n":2}`, `{"n":1}`, `{"n":3}`, `{"n":1}`, `{"n":4}`, `{"n":1}`).Replace(calls("look_at_tide", "look_at_tide", "look_at_tide", "look_at_tide"))
	sv := g.serveTools(scripted(t, script), registry(t, look), func(c *Config) { c.ToolLoop.Breakers.SameError = 3 })
	id := sv.newChat(g.test.ID)
	events, _, _ := sv.send(g.test.ID, id, `{"text":"Do the task."}`)
	end := last(t, events)
	if end.Status != StatusDone || end.StopReason != StopStepLimit || ran.Load() != 3 {
		t.Fatalf("it ran %d times and ended as %+v", ran.Load(), end)
	}
	got := results(t, events)
	if second := said(got["call_2"]); strings.Contains(second, "Keystone:") {
		t.Errorf("the second call already says %q", second)
	}
	if r := got["call_3"]; len(r.Content) != 2 || !strings.Contains(r.Content[1].Text, "failed the same way 3 times") {
		t.Errorf("the third call gave %+v", r)
	}
	if r := got["call_4"]; !strings.Contains(said(r), "going round in circles") {
		t.Errorf("the call after it gave %+v", r)
	}
	var kept ChatReply
	sv.call(g.test.ID, "GET", "chats/"+id, "", http.StatusOK, &kept)
	if note := kept.Messages[len(kept.Messages)-1]; !strings.Contains(note.Blocks[0].Text, "the same step kept ending the same way") {
		t.Errorf("the chat ends with %+v", note)
	}
	s, err := g.install.Store(g.test.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	open, err := problems.List(context.Background(), s)
	if err != nil || len(open) != 1 || open[0].Key != "loop.look_at_tide" || open[0].Link != "/chats/"+id || time.Since(open[0].Last) > time.Minute {
		t.Errorf("the problems list holds %+v (%v)", open, err)
	}
}

// One that does as it is told ends the turn in its own words.
func TestARunThatStopsWhenToldEndsInItsOwnWords(t *testing.T) {
	g := newRig(t)
	var ran atomic.Int32
	script := strings.ReplaceAll(calls("count", "count"), `{"n":2}`, `{"n":1}`)
	sv := g.serveTools(scripted(t, script), registry(t, counting("count", true, &ran, nil)), func(c *Config) { c.ToolLoop.Breakers.SameResult = 2 })
	events, _, _ := sv.send(g.test.ID, sv.newChat(g.test.ID), `{"text":"Do the task."}`)
	if end := last(t, events); end.Status != StatusDone || end.StopReason == StopStepLimit || joined(t, events, EventText) != "All done." {
		t.Errorf("it ended as %+v, saying %q", end, joined(t, events, EventText))
	}
}
