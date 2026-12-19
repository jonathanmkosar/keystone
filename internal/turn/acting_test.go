package turn

import (
	"context"
	"strings"
	"testing"

	"keystone/internal/audit"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/internal/tools"
	"keystone/settings"
)

// systemsOf gives the standing instructions of each model call of a request.
func (g *rig) systemsOf(requestID string) []string {
	g.t.Helper()
	var out []string
	g.with(g.test.ID, func(s *tenant.Store) {
		all, err := audit.List(context.Background(), s, audit.Filter{Kind: audit.KindModel, RequestID: requestID})
		if err != nil {
			g.t.Fatal(err)
		}
		for _, e := range all {
			if e.Sent == "" {
				continue
			}
			req, err := seam.DecodeRequest([]byte(e.Sent))
			if err != nil || len(req.System) == 0 {
				g.t.Fatalf("a model call's request does not read: %v", err)
			}
			out = append(out, req.System[0].Text)
		}
	})
	if len(out) == 0 {
		g.t.Fatal("the request made no model call")
	}
	return out
}

// The agent is told that it acts for the person, and what it does when it
// is unsure, in every call that offers tools. Each paragraph is the
// person's to reword, and an empty one adds nothing (P10-22).
func TestTheAgentIsToldItActsForThePerson(t *testing.T) {
	reg, _ := settings.Registry()
	words := func(key string) string {
		st, ok := settings.Lookup(reg, key)
		if !ok || strings.TrimSpace(st.Default) == "" {
			t.Fatalf("the setting %s has no words", key)
		}
		return st.Default
	}
	act, unsure := words(KeyActForMe), words(KeyAskWhenUnsure)
	run := func(g *rig) []string {
		tr := registry(t, tools.Tool{Name: "read_tide", Description: "Reads the tide table. A tool for a test.", InputSchema: anyInput, ReadOnly: true, Inside: true,
			Run: func(context.Context, tools.Input) (string, error) { return "High water at six.", nil }})
		sv := g.serveTools(scripted(t, actingScripts), tr, nil)
		resp := sv.request(g.test.ID, "POST", "chats/"+sv.newChat(g.test.ID)+"/turns", `{"text":"When is high water?"}`, nil)
		defer resp.Body.Close()
		if end := last(t, readEvents(t, resp.Body, func(event) {})); end.Status != StatusDone {
			t.Fatalf("the turn ended as %+v", end)
		}
		return g.systemsOf(resp.Header.Get("X-Request-Id"))
	}

	g := newRig(t)
	for _, sys := range run(g) {
		if !strings.Contains(sys, act) || !strings.Contains(sys, unsure) {
			t.Fatalf("a call that offers tools was told:\n%s", sys)
		}
		if strings.Index(sys, act) > strings.Index(sys, unsure) {
			t.Error("what to do when unsure is said before the agent is told it acts")
		}
	}

	g = newRig(t)
	g.with(g.test.ID, func(s *tenant.Store) {
		for key, value := range map[string]string{KeyActForMe: "", KeyAskWhenUnsure: "Ask the harbour office."} {
			if err := tenantsettings.Set(context.Background(), s, reg, tenantsettings.Person, key, value); err != nil {
				t.Fatal(err)
			}
		}
	})
	for _, sys := range run(g) {
		if strings.Contains(sys, act) || strings.Contains(sys, unsure) || !strings.Contains(sys, "Ask the harbour office.") {
			t.Fatalf("with the paragraphs reworded a call was told:\n%s", sys)
		}
	}
}

// The model reads the tide table and answers.
var actingScripts = `{"test_data":true,"scripts":[
	{"name":"tide","when":{"user_text":"When is high water?"},"steps":[
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"tool_call","id":"call_tide","name":"read_tide","input":{}}]},"stop_reason":"tool_call","usage":{"input_tokens":10,"output_tokens":5}}},
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"At six."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]}
]}`
