package turn

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"keystone/internal/tenant"
	"keystone/internal/tools/browser"
)

// Every site a test names here is one the shipped block list holds or an
// invented one.

const allowSiteScripts = `{"test_data":true,"scripts":[
	{"name":"allow","when":{"user_text":"Open the payment site."},"steps":[
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"tool_call","id":"call_allow","name":"browser_allow_site","input":{"site":"paypal.com"}}]},"stop_reason":"tool_call","usage":{"input_tokens":10,"output_tokens":5}}},
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"The step says what happened."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]},
	{"name":"anything else","when":{},"steps":[{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"A plain answer."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]}
]}`

// P10-26: only the person's own answer opens a site the block list closes.
// The tool asks in a chat that read nothing from outside, cannot be set to
// always, lists nothing when declined, and lists the site when allowed.
func TestOnlyThePersonsAnswerOpensASiteTheListCloses(t *testing.T) {
	g := newRig(t)
	sv := g.serveTools(scripted(t, allowSiteScripts), browserRegistry(t, plantedFake()), nil)
	isListed := func() bool {
		found := false
		g.with(g.test.ID, func(s *tenant.Store) {
			sites, err := browser.Sites(context.Background(), s)
			if err != nil {
				t.Fatal(err)
			}
			for _, x := range sites {
				found = found || x.Domain == "paypal.com"
			}
		})
		return found
	}

	var refusal struct {
		Error string `json:"error"`
	}
	sv.call(g.test.ID, "PUT", "tools/"+browser.AllowSiteName+"/policy", `{"policy":"always"}`, http.StatusBadRequest, &refusal)
	if !strings.Contains(refusal.Error, "always asks") {
		t.Errorf("setting browser_allow_site to always answered %+v", refusal)
	}

	var cards []Approval
	id := sv.newChat(g.test.ID)
	events, _, _ := sv.sendAnswering(g.test.ID, id, `{"text":"Open the payment site."}`, "decline", func(a Approval) { cards = append(cards, a) })
	if end := last(t, events); end.Status != StatusDone {
		t.Fatalf("the turn ended as %+v", end)
	}
	if len(cards) != 1 || cards[0].Tool != browser.AllowSiteName || !strings.Contains(cards[0].Summary, "open paypal.com and every name under it") || !strings.Contains(cards[0].Why, "Only your answer opens it") {
		t.Fatalf("the card asked %+v", cards)
	}
	if isListed() {
		t.Fatal("declined, the site was listed")
	}

	id = sv.newChat(g.test.ID)
	events, _, _ = sv.sendAnswering(g.test.ID, id, `{"text":"Open the payment site."}`, "approve", nil)
	if r := results(t, events)["call_allow"]; r.IsError || !strings.Contains(said(r), "The person allowed paypal.com") {
		t.Errorf("allowed, the call gave %q", said(r))
	}
	if !isListed() {
		t.Error("allowed, the site was not listed")
	}
}
