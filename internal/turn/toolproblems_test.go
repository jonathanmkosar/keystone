package turn

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/audit"
	"github.com/jonathanmkosar/keystone/internal/connectors"
	"github.com/jonathanmkosar/keystone/internal/google/googletest"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tools"
)

// Why a tool failed, for the chat screen (decision 1014), on the real
// routes with the fake provider and the stand-in Google on this machine.
// Every name, message and event is invented.

const problemScripts = `{"test_data":true,"scripts":[
	{"name":"a missing message","when":{"user_text":"Read the message that is not there."},"steps":[
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"tool_call","id":"call_missing","name":"gmail_read","input":{"id":"nosuchmessage"}}]},"stop_reason":"tool_call","usage":{"input_tokens":10,"output_tokens":5}}},
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"There is no such message."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]},
	{"name":"the brief","when":{"user_text":"Read my calendar and my mail."},"steps":[
		{"reply":{"message":{"role":"assistant","blocks":[
			{"type":"tool_call","id":"call_calendar","name":"calendar_list_events","input":{}},
			{"type":"tool_call","id":"call_mail","name":"gmail_search","input":{}}]},"stop_reason":"tool_call","usage":{"input_tokens":10,"output_tokens":5}}},
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"I could not read either."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]},
	{"name":"anything else","when":{},"steps":[{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"A plain answer."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]}
]}`

// problemsOf reads the tool_problems of a chat's messages as the chat's
// route gives them, by the call's id.
func (sv *served) problemsOf(tenantID, chatID string) map[string]ToolProblem {
	sv.g.t.Helper()
	var reply ChatReply
	sv.call(tenantID, "GET", "chats/"+chatID, "", http.StatusOK, &reply)
	out := map[string]ToolProblem{}
	for _, m := range reply.Messages {
		for _, p := range m.ToolProblems {
			out[p.ID] = p
		}
	}
	return out
}

func TestATurnSaysWhyAConnectorsToolFailedBesideItsWords(t *testing.T) {
	g := newRig(t)
	stand := googletest.New()
	sv := g.serveGoogle(stand, scripted(t, problemScripts))
	id := sv.newChat(g.test.ID)

	// A tool that failed for a reason of its own says nothing more.
	events, _, _ := sv.send(g.test.ID, id, `{"text":"Read the message that is not there."}`)
	if end := last(t, events); end.Status != StatusDone {
		t.Fatalf("the turn ended as %+v", end)
	}
	if r := results(t, events)["call_missing"]; !r.IsError || r.Code != "" || r.Connector != "" {
		t.Errorf("a message that is not there gave %+v", r)
	}
	if got := sv.problemsOf(g.test.ID, id); len(got) != 0 {
		t.Errorf("the chat says why of a tool that could not say: %+v", got)
	}

	// The sign-in is gone from the vault: both Google tools fail for it.
	g.with(g.test.ID, func(s *tenant.Store) {
		if err := s.Secrets().Delete(connectors.GoogleSecret); err != nil {
			t.Fatal(err)
		}
	})
	events, _, requestID := sv.send(g.test.ID, id, `{"text":"Read my calendar and my mail."}`)
	if end := last(t, events); end.Status != StatusDone {
		t.Fatalf("the turn ended as %+v", end)
	}
	got := results(t, events)
	for _, call := range []string{"call_calendar", "call_mail"} {
		r := got[call]
		if !r.IsError || r.Code != tools.ProblemSignInGone || r.Connector != "Google" {
			t.Errorf("%s came back as %+v, want the code %s for Google", call, r, tools.ProblemSignInGone)
		}
		// The words are the model's, as they were before the code.
		if text := said(r); !strings.Contains(text, "connector could not take the call: Google is not connected") || strings.Contains(text, tools.ProblemSignInGone) {
			t.Errorf("%s says %q", call, text)
		}
	}
	// The message event that holds the results says it too.
	var held []ToolProblem
	for _, e := range events {
		if e.name == EventMessage {
			var m Message
			e.into(t, &m)
			held = append(held, m.ToolProblems...)
		}
	}
	if len(held) != 2 || held[0] != (ToolProblem{ID: "call_calendar", Code: tools.ProblemSignInGone, Connector: "Google"}) || held[1].ID != "call_mail" {
		t.Errorf("the message events hold %+v", held)
	}
	// Read again, the chat says the same, and still nothing of the first turn's tool.
	again := sv.problemsOf(g.test.ID, id)
	if len(again) != 2 || again["call_calendar"] != held[0] || again["call_mail"] != held[1] {
		t.Errorf("read again, the chat says %+v", again)
	}

	// Nothing a model is sent, and nothing the audit log keeps, holds the code.
	g.with(g.test.ID, func(s *tenant.Store) {
		rows, err := s.DB().Query("SELECT content FROM messages WHERE chat_id = ?", id)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		n := 0
		for rows.Next() {
			var content string
			if err := rows.Scan(&content); err != nil {
				t.Fatal(err)
			}
			n++
			if strings.Contains(content, tools.ProblemSignInGone) || strings.Contains(content, "tool_problems") {
				t.Errorf("a stored message holds the code: %s", content)
			}
		}
		if n == 0 {
			t.Error("the chat has no stored messages")
		}
		entries, err := audit.List(context.Background(), s, audit.Filter{RequestID: requestID})
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) == 0 {
			t.Error("the turn left nothing in the audit log")
		}
		for _, e := range entries {
			if strings.Contains(e.Sent, tools.ProblemSignInGone) || strings.Contains(e.Received, tools.ProblemSignInGone) {
				t.Errorf("the audit log's %s entry of %s holds the code", e.Kind, e.Action)
			}
		}
	})
}
