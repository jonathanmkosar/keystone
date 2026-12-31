package turn

import (
	"context"
	"strings"
	"testing"

	"keystone/internal/adapters"
	"keystone/internal/tenantsettings"
	"keystone/internal/tools"
)

const askLetters = "What came in the post?"

// mailRig is a person with a tool that reads mail, and the models given.
func mailRig(t *testing.T, local bool) (*rig, *served, *recapEars) {
	g := newRig(t)
	p := scripted(t, `{"test_data":true,"scripts":[
		{"name":"post","when":{"user_text":"What came in the post?"},"steps":[
			{"reply":{"message":{"role":"assistant","blocks":[{"type":"tool_call","id":"call_post","name":"post_read","input":{}}]},"stop_reason":"tool_call","usage":{"input_tokens":10,"output_tokens":5}}},
			{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"Told."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]},
		{"name":"anything else","when":{},"steps":[{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"A plain answer."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]}
	]}`)
	h := &recapEars{sent: map[string][]string{}, p: p}
	g.extra = adapters.Set{recapHouse.Adapter: h.builder, recapPaid.Adapter: h.builder}
	if local {
		g.addModels(recapHouse, recapPaid)
	} else {
		g.addModels(recapPaid)
	}
	g.set(tenantsettings.Person, KeyTitleAuto, "false")
	g.set(tenantsettings.Person, KeyRecap, "false")
	g.set(tenantsettings.Person, KeyMailTools, "gmail_read post_*")
	sv := g.serveAttach(nil)
	if err := sv.runner.o.Tools.Add(tools.Tool{Name: "post_read", Description: "Reads the post.", InputSchema: anyInput, ReadOnly: true,
		Run: func(context.Context, tools.Input) (string, error) { return "The lamp oil comes on Tuesday.", nil }}); err != nil {
		t.Fatal(err)
	}
	return g, sv, h
}

// A chat on a hosted model that reads mail goes on with a local one, in the
// same turn and after it, and the hosted model is sent none of the mail.
func TestAChatThatReadsMailGoesOnPrivately(t *testing.T) {
	g, sv, h := mailRig(t, true)
	id := sv.newChat(g.ordinary.ID)
	events, _, _ := sv.send(g.ordinary.ID, id, ask(askLetters, recapPaid.Name))
	if end := last(t, events); end.Status != StatusDone || end.Model != recapHouse.Name {
		t.Fatalf("the turn ended as %+v", end)
	}
	if res := results(t, events)["call_post"]; res.IsError || !strings.Contains(said(res), "lamp oil") {
		t.Fatalf("the mail was given as %+v", res)
	}
	if strings.Contains(h.all(recapPaid.Name), "lamp oil") || !strings.Contains(h.all(recapHouse.Name), "lamp oil") {
		t.Fatal("the mail went to the hosted model, or not to the local one")
	}
	if !g.heldChat(id) {
		t.Fatal("a chat that read mail is not held")
	}
	before := len(h.all(recapPaid.Name))
	events, _, _ = sv.send(g.ordinary.ID, id, `{"text":"And then?"}`)
	if end := last(t, events); end.Status != StatusDone || end.Model != recapHouse.Name || len(h.all(recapPaid.Name)) != before {
		t.Fatalf("the next message was answered as %+v", end)
	}
	// Another chat is as it was.
	other := sv.newChat(g.ordinary.ID)
	events, _, _ = sv.send(g.ordinary.ID, other, ask("Hello there", recapPaid.Name))
	if end := last(t, events); end.Model != recapPaid.Name || g.heldChat(other) {
		t.Errorf("a chat that read no mail ended as %+v", end)
	}
}

// With no model that may read it the mail is not read, and the model is
// told what to say.
func TestMailIsNotReadWithNoPrivateModel(t *testing.T) {
	g, sv, h := mailRig(t, false)
	id := sv.newChat(g.ordinary.ID)
	events, _, _ := sv.send(g.ordinary.ID, id, ask(askLetters, recapPaid.Name))
	if end := last(t, events); end.Status != StatusDone {
		t.Fatalf("the turn ended as %+v", end)
	}
	if res := results(t, events)["call_post"]; !res.IsError || !strings.Contains(said(res), "Keep chats with mail private") {
		t.Fatalf("the model was told %s", said(res))
	}
	if strings.Contains(h.all(recapPaid.Name), "lamp oil") || g.heldChat(id) {
		t.Error("the mail was read, or the chat is held with nothing in it")
	}
}

// Off, the model the chat is on reads it, and nothing is held.
func TestAHostedModelReadsMailWhenThePersonSaysSo(t *testing.T) {
	g, sv, h := mailRig(t, true)
	g.set(tenantsettings.Person, KeyMailPrivate, "false")
	id := sv.newChat(g.ordinary.ID)
	events, _, _ := sv.send(g.ordinary.ID, id, ask(askLetters, recapPaid.Name))
	if end := last(t, events); end.Model != recapPaid.Name || !strings.Contains(h.all(recapPaid.Name), "lamp oil") || g.heldChat(id) {
		t.Fatalf("the turn ended as %+v", end)
	}
}

func TestNamesInAList(t *testing.T) {
	for name, want := range map[string]bool{"gmail_read": true, "gmail_send": false, "post_read": true, "post": false} {
		if got := namedIn("gmail_read  post_*", name); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
