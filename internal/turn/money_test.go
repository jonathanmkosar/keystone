package turn

import (
	"context"
	"strings"
	"testing"
	"time"

	"keystone/internal/adapters"
	"keystone/internal/knowledge/recall"
	"keystone/internal/money"
	"keystone/internal/moneyapi"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
)

// moneyRig is a person with one account, a local model with a hosted
// fallback, and a hosted model. Every name and amount is invented.
func moneyRig(t *testing.T) (*rig, *served, *recapEars) {
	g := newRig(t)
	p := scripted(t, `{"test_data":true,"scripts":[
		{"name":"money","when":{"user_text":"What did I spend at the market?"},"steps":[
			{"reply":{"message":{"role":"assistant","blocks":[{"type":"tool_call","id":"call_money","name":"read_money","input":{"list":true,"find":"market"}}]},"stop_reason":"tool_call","usage":{"input_tokens":10,"output_tokens":5}}},
			{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"Told."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]},
		{"name":"anything else","when":{},"steps":[{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"A plain answer."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]}
	]}`)
	h := &recapEars{sent: map[string][]string{}, p: p}
	g.extra = adapters.Set{recapHouse.Adapter: h.builder, recapPaid.Adapter: h.builder}
	g.addModels(recapHouse, recapPaid)
	g.set(tenantsettings.Person, KeyTitleAuto, "false")
	g.set(tenantsettings.Person, KeyRecap, "false")
	return g, g.serveAttach(nil), h
}

func (g *rig) addMoney() {
	g.with(g.ordinary.ID, func(s *tenant.Store) {
		f, err := money.Read([]byte("Date,Description,Amount\n2026-03-05,HARBOUR MARKET,-61.37\n"), false)
		if err == nil {
			_, err = money.Keep(context.Background(), s, f, "a.csv", money.Into{Name: "Checking"}, time.Now())
		}
		if err != nil {
			g.t.Fatal(err)
		}
	})
}

func (g *rig) heldChat(id string) (held bool) {
	g.with(g.ordinary.ID, func(s *tenant.Store) {
		var err error
		if held, err = recall.Held(context.Background(), s, id); err != nil {
			g.t.Fatal(err)
		}
	})
	return held
}

const askMoney = "What did I spend at the market?"

// A person's money goes to a local model alone, and the chat that has read
// it stays with such models.
func TestMoneyIsReadByALocalModelAlone(t *testing.T) {
	g, sv, h := moneyRig(t)
	// With no account there is no tool and no word of it.
	plain := sv.newChat(g.ordinary.ID)
	sv.send(g.ordinary.ID, plain, ask("Hello there", recapHouse.Name))
	if sent := h.all(recapHouse.Name); strings.Contains(sent, moneyapi.ToolName) || strings.Contains(sent, "bank and card accounts") {
		t.Fatal("a person with no account was offered their money")
	}
	g.addMoney()

	hosted := sv.newChat(g.ordinary.ID)
	events, _, _ := sv.send(g.ordinary.ID, hosted, ask(askMoney, recapPaid.Name))
	if end := last(t, events); end.Status != StatusDone {
		t.Fatalf("the hosted turn ended as %+v", end)
	}
	if res := results(t, events)["call_money"]; !res.IsError {
		t.Fatalf("the hosted model was given: %s", said(res))
	}
	if sent := h.all(recapPaid.Name); strings.Contains(sent, "61.37") || strings.Contains(sent, moneyapi.ToolDescription[:40]) || !strings.Contains(sent, "bank and card accounts") {
		t.Fatalf("what the hosted model was sent:\n%s", sent)
	}
	if g.heldChat(hosted) {
		t.Error("a chat that was given nothing is held")
	}

	// A local model with a hosted fallback may fall to it, so it is not
	// given either.
	g.set(tenantsettings.Person, KeyFallbackModels, recapPaid.Name)
	mixed := sv.newChat(g.ordinary.ID)
	events, _, _ = sv.send(g.ordinary.ID, mixed, ask(askMoney, recapHouse.Name))
	if res := results(t, events)["call_money"]; !res.IsError {
		t.Fatalf("a route with a hosted model in it was given: %s", said(res))
	}
	g.set(tenantsettings.Person, KeyFallbackModels, "")

	local := sv.newChat(g.ordinary.ID)
	events, _, _ = sv.send(g.ordinary.ID, local, ask(askMoney, recapHouse.Name))
	if res := results(t, events)["call_money"]; res.IsError || !strings.Contains(said(res), "-$61.37 HARBOUR MARKET") {
		t.Fatalf("the local model was given %+v: %s", res, said(res))
	}
	if !g.heldChat(local) {
		t.Fatal("a chat that has read the person's money is not held")
	}
	before := len(h.all(recapPaid.Name))
	sv.send(g.ordinary.ID, local, ask("And now?", recapPaid.Name))
	if len(h.all(recapPaid.Name)) != before {
		t.Error("a held chat was sent to a hosted model")
	}
}

// With the person's say-so a hosted model reads it, and nothing is held.
func TestAHostedModelReadsMoneyWhenThePersonSaysSo(t *testing.T) {
	g, sv, _ := moneyRig(t)
	g.addMoney()
	g.set(tenantsettings.Person, moneyapi.KeyHostedModels, "true")
	chatID := sv.newChat(g.ordinary.ID)
	events, _, _ := sv.send(g.ordinary.ID, chatID, ask(askMoney, recapPaid.Name))
	if res := results(t, events)["call_money"]; res.IsError || !strings.Contains(said(res), "61.37") {
		t.Fatalf("the hosted model was given %+v: %s", res, said(res))
	}
	if g.heldChat(chatID) {
		t.Error("the chat is held though the person let hosted models read it")
	}
	// Payees are other people's words, so what follows is reviewed as
	// after any outside content.
	g.with(g.ordinary.ID, func(s *tenant.Store) {
		if !ChatReadOutside(context.Background(), s, chatID) {
			t.Error("a chat that read payees is not marked as having read outside content")
		}
	})
}
