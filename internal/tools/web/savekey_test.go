package web

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"keystone/internal/chat"
	"keystone/internal/models"
	"keystone/internal/seam"
	"keystone/internal/tools"
	"keystone/internal/tools/approval"
)

// Every key here is invented.
const savedKey = "tvly-invented-key-for-a-test-0042"

// save runs save_search_key with the person's own answer to the call.
func (g *rig) save(input string, agreed bool) (string, tools.Result) {
	g.t.Helper()
	return g.saveIn(g.chatOn("house-small"), input, agreed)
}

// chatOn makes a chat whose one turn ran on the model named.
func (g *rig) chatOn(model string) string {
	g.t.Helper()
	c, err := chat.Create(g.store)
	if err != nil {
		g.t.Fatal(err)
	}
	if _, err := g.store.DB().Exec("INSERT INTO turns (id, chat_id, status, request_id, actor, input, model, created_at) VALUES (?, ?, 'running', 'req', 'person', '{}', ?, '2026-12-19T10:00:00Z')", "turn-"+c.ID, c.ID, model); err != nil {
		g.t.Fatal(err)
	}
	return c.ID
}

func (g *rig) saveIn(chatID, input string, agreed bool) (string, tools.Result) {
	g.t.Helper()
	c := tools.Call{Store: g.store, RequestID: "req-key", Actor: "person", ChatID: chatID, ID: "call_key", Name: SaveKeyName, Input: json.RawMessage(input)}
	if agreed {
		c.Approval = approval.Decide(approval.Call{Tool: SaveKeyName, Input: c.Input, Policy: approval.Always}).Approval
	}
	res := g.reg.Run(context.Background(), c)
	return seam.Text(seam.Message{Blocks: res.Block.Content}), res
}

// The agent saves a key it read for the person: a first key makes their
// provider, a second replaces the key, and no answer holds the key.
func TestTheAgentSavesASearchKey(t *testing.T) {
	o := testOptions("http://127.0.0.1:9/search")
	g := newRig(t, o, "", fetcher{})
	ctx := context.Background()
	if err := AddSaveKey(g.reg, o); err != nil {
		t.Fatal(err)
	}
	for _, m := range []models.Model{
		{Name: "house-small", Label: "House small", Adapter: "fake", Class: models.ClassLocal, ContextWindow: 8192, OutputLimit: 512, Capabilities: []models.Capability{models.CapTools}},
		{Name: "cloud-large", Label: "Cloud large", Adapter: models.AdapterAnthropic, Endpoint: "https://api.provider-one.example", ProviderModel: "example-1", Class: models.ClassHosted, ContextWindow: 8192, OutputLimit: 512, Capabilities: []models.Capability{models.CapTools}},
	} {
		if err := models.Add(ctx, g.store, models.Limits{MaxModels: 5}, m); err != nil {
			t.Fatal(err)
		}
	}

	tool, ok := g.reg.Get(SaveKeyName)
	if !ok || tool.ReadOnly || !tool.Inside {
		t.Fatalf("save_search_key is registered as %+v, %v", tool, ok)
	}
	in := `{"kind":"Tavily","key":"` + savedKey + `"}`
	if card := tools.Summary(tool, json.RawMessage(in)); !strings.Contains(card, "0042") || !strings.Contains(card, "tavily") || strings.Contains(card, savedKey) {
		t.Errorf("the card reads %q", card)
	}

	// It changes something, so with no answer from the person it does not run.
	if text, res := g.save(in, false); res.Status == tools.StatusOK {
		t.Fatalf("the key was saved with no approval: %s", text)
	}
	if list, _ := Own(g.store, nil).List(ctx); len(list) != 0 {
		t.Fatalf("a refused call left %d providers", len(list))
	}

	// The key passes through the model, so a chat on a hosted model, a chat
	// with no turn and a chat on a model the registry does not hold save none.
	for name, chatID := range map[string]string{"a hosted model": g.chatOn("cloud-large"), "an unknown model": g.chatOn("harbour-9"), "no chat": ""} {
		if text, res := g.saveIn(chatID, in, true); res.Status == tools.StatusOK || !strings.Contains(text, "not local or trusted") {
			t.Errorf("%s: the key was taken: %q, %s", name, text, res.Status)
		}
	}
	if list, _ := Own(g.store, nil).List(ctx); len(list) != 0 {
		t.Fatalf("a hosted model's call left %d providers", len(list))
	}

	text, res := g.save(in, true)
	if res.Status != tools.StatusOK || !strings.Contains(text, "tavily") || !strings.Contains(text, "0042") || strings.Contains(text, savedKey) {
		t.Fatalf("saving answered %q, %s", text, res.Status)
	}
	list, err := Own(g.store, nil).List(ctx)
	if err != nil || len(list) != 1 || list[0].Name != "tavily" || list[0].Kind != KindTavily || !list[0].Enabled || !list[0].KeySet {
		t.Fatalf("the providers are %+v, %v", list, err)
	}
	if got, ok, err := g.store.Secrets().Get(list[0].Key); err != nil || !ok || got != savedKey {
		t.Errorf("the vault holds another key: %v", err)
	}

	// A second key for the same service replaces the first, on the same provider.
	next := "tvly-invented-key-for-a-test-0077"
	if text, res := g.save(`{"kind":"tavily","key":"`+next+`"}`, true); res.Status != tools.StatusOK || !strings.Contains(text, "0077") {
		t.Fatalf("the second key answered %q, %s", text, res.Status)
	}
	list, _ = Own(g.store, nil).List(ctx)
	if len(list) != 1 {
		t.Fatalf("a second key made %d providers", len(list))
	}
	if got, _, _ := g.store.Secrets().Get(list[0].Key); got != next {
		t.Error("the second key did not replace the first")
	}

	// What is no key is not saved, and the answer says why.
	for name, bad := range map[string]string{
		"a kind that is none":     `{"kind":"harbour","key":"` + savedKey + `"}`,
		"a kind that takes none":  `{"kind":"searxng","key":"` + savedKey + `"}`,
		"a short key":             `{"kind":"tavily","key":"tvly-1"}`,
		"a key with words around": `{"kind":"tavily","key":"the key is ` + savedKey + `"}`,
		"a key the page hid":      `{"kind":"tavily","key":"tvly-••••••••••••0042"}`,
		"no key":                  `{"kind":"tavily"}`,
	} {
		in := json.RawMessage(bad)
		c := tools.Call{Store: g.store, RequestID: "req-bad", Actor: "person", ChatID: g.chatOn("house-small"), ID: "call_bad", Name: SaveKeyName, Input: in,
			Approval: approval.Decide(approval.Call{Tool: SaveKeyName, Input: in, Policy: approval.Always}).Approval}
		if res := g.reg.Run(ctx, c); res.Status == tools.StatusOK {
			t.Errorf("%s was saved", name)
		}
	}
	if got, _, _ := g.store.Secrets().Get(list[0].Key); got != next {
		t.Error("a refused key changed the stored one")
	}
}
