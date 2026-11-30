package turn

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/audit"
	"github.com/jonathanmkosar/keystone/internal/models"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/settings"
)

// Thinking levels (P10-17). Every model and message here is invented.

// serveThinking starts a server as serve does, with the thinking routes
// beside the chat and turn routes.
func (g *rig) serveThinking() *served {
	g.t.Helper()
	sv := g.serve(nil)
	h, err := api.Handler(api.Options{Install: g.install, MaxBodyBytes: 1 << 20, Heartbeat: time.Minute}, append(Routes(sv.runner), ThinkingRoutes(sv.runner)...))
	if err != nil {
		g.t.Fatal(err)
	}
	sv.server.Close()
	sv.server = httptest.NewServer(h)
	return sv
}

func (sv *served) setThinking(tenantID, chatID, level string, want int) ChatThinkingReply {
	sv.g.t.Helper()
	body, _ := json.Marshal(ChatThinkingBody{Thinking: level})
	var reply ChatThinkingReply
	sv.call(tenantID, "PUT", "chats/"+chatID+"/thinking", string(body), want, &reply)
	return reply
}

func TestTheThinkingRoutes(t *testing.T) {
	g := newRig(t)
	sv := g.serveThinking()
	id := sv.newChat(g.ordinary.ID)

	var got ChatThinkingReply
	sv.call(g.ordinary.ID, "GET", "chats/"+id+"/thinking", "", http.StatusOK, &got)
	if got.ChatID != id || got.Thinking != ThinkingAuto || !slices.Equal(got.Choices, []string{"auto", "off", "low", "medium", "high", "xhigh", "max"}) {
		t.Fatalf("a new chat's thinking is %+v", got)
	}
	if got = sv.setThinking(g.ordinary.ID, id, "xhigh", http.StatusOK); got.Thinking != "xhigh" {
		t.Fatalf("after choosing xhigh: %+v", got)
	}
	sv.call(g.ordinary.ID, "GET", "chats/"+id+"/thinking", "", http.StatusOK, &got)
	if got.Thinking != "xhigh" {
		t.Fatalf("xhigh was not kept: %+v", got)
	}
	sv.setThinking(g.ordinary.ID, id, "loud", http.StatusBadRequest)
	sv.setThinking(g.ordinary.ID, id, "", http.StatusBadRequest)
	if got = sv.setThinking(g.ordinary.ID, id, "auto", http.StatusOK); got.Thinking != ThinkingAuto {
		t.Fatalf("after choosing auto: %+v", got)
	}
	g.with(g.ordinary.ID, func(s *tenant.Store) {
		var n int
		if err := s.DB().QueryRow("SELECT count(*) FROM chat_thinking").Scan(&n); err != nil || n != 0 {
			t.Fatalf("auto left %d rows (%v)", n, err)
		}
	})
	// Another person's chat is not found.
	other := sv.newChat(g.test.ID)
	sv.call(g.ordinary.ID, "GET", "chats/"+other+"/thinking", "", http.StatusNotFound, nil)
	sv.setThinking(g.ordinary.ID, other, "low", http.StatusNotFound)
}

// The test tenant's model, played by the fake provider, takes the fake's
// test levels, and the model route says so.
func TestTheModelRouteCarriesEachModelsLevels(t *testing.T) {
	g := newRig(t)
	sv := g.serve(nil)
	id := sv.newChat(g.test.ID)
	var choice ModelChoice
	sv.call(g.test.ID, "GET", "chats/"+id+"/model", "", http.StatusOK, &choice)
	if choice.Model == nil || !slices.Equal(choice.Model.ThinkingLevels, []string{"off", "low", "medium", "high"}) {
		t.Fatalf("the test model's levels are %+v", choice.Model)
	}
}

// The shipped default levels read, and an Anthropic effort model takes all
// five levels and off.
func TestTheShippedDefaultLevelsRead(t *testing.T) {
	reg, err := settings.Registry()
	if err != nil {
		t.Fatal(err)
	}
	d, err := models.DefaultsFrom(func(key string) string {
		st, ok := settings.Lookup(reg, key)
		if !ok {
			t.Fatalf("%s is not in the registry", key)
		}
		return st.Default
	})
	if err != nil {
		t.Fatal(err)
	}
	effort := models.Model{Adapter: models.AdapterAnthropic, ProviderModel: "claude-opus-4-8-example", Capabilities: []models.Capability{models.CapThinking}}
	if got := models.LevelsFor(effort, d); !slices.Equal(got, models.ThinkingLevels()) {
		t.Errorf("an effort model takes %v", got)
	}
	plain := models.Model{Adapter: models.AdapterChatCompletions, Capabilities: []models.Capability{models.CapThinking}}
	if got := models.LevelsFor(plain, d); got != nil {
		t.Errorf("a Chat Completions entry with no list takes %v", got)
	}
}

// A chat's level goes on each call's request: the level, the nearest one
// the model lists, or off with no thinking tokens; auto leaves the call as
// it was, with the thinking allowance.
func TestAChatsLevelGoesOnTheRequest(t *testing.T) {
	g := newRig(t)
	sv := g.serveThinking()
	id := sv.newChat(g.ordinary.ID)
	g.with(g.ordinary.ID, func(s *tenant.Store) {
		ctx := context.Background()
		m := models.Model{Name: "house-scripted", Label: "House Scripted", Adapter: models.AdapterFake, ContextWindow: 8192, OutputLimit: 1024, Class: models.ClassLocal,
			Capabilities: []models.Capability{models.CapThinking}, ThinkingLevels: []string{"off", "low", "xhigh"}}
		if err := models.Add(ctx, s, models.Limits{MaxModels: 5}, m); err != nil {
			t.Fatal(err)
		}
		reg, err := settings.Registry()
		if err != nil {
			t.Fatal(err)
		}
		if err := tenantsettings.Set(ctx, s, reg, tenantsettings.Person, KeyThinkingTokens, "4096"); err != nil {
			t.Fatal(err)
		}
	})
	sentWith := func(level string) seam.Request {
		t.Helper()
		if level != "" {
			sv.setThinking(g.ordinary.ID, id, level, http.StatusOK)
		}
		body, _ := json.Marshal(SendBody{Text: bakery})
		events, _, requestID := sv.send(g.ordinary.ID, id, string(body))
		if end := last(t, events); end.Status != StatusDone {
			t.Fatalf("%s: the turn ended as %+v", level, end)
		}
		var sent seam.Request
		g.with(g.ordinary.ID, func(s *tenant.Store) {
			entries, err := audit.List(context.Background(), s, audit.Filter{RequestID: requestID, Kind: audit.KindModel})
			if err != nil || len(entries) == 0 {
				t.Fatalf("%s: no model call is recorded (%v)", level, err)
			}
			if sent, err = seam.DecodeRequest([]byte(entries[0].Sent)); err != nil {
				t.Fatal(err)
			}
		})
		return sent
	}
	if r := sentWith(""); r.Effort != "" || r.NoThinking || r.ThinkingTokens != 4096 {
		t.Errorf("auto: effort %q, off %v, thinking tokens %d", r.Effort, r.NoThinking, r.ThinkingTokens)
	}
	if r := sentWith("xhigh"); r.Effort != seam.EffortXHigh || r.NoThinking {
		t.Errorf("xhigh: effort %q, off %v", r.Effort, r.NoThinking)
	}
	if r := sentWith("high"); r.Effort != seam.EffortXHigh {
		t.Errorf("high, which the model does not list: effort %q, want the nearest, xhigh", r.Effort)
	}
	if r := sentWith("medium"); r.Effort != seam.EffortLow {
		t.Errorf("medium, between low and xhigh: effort %q, want the lower, low", r.Effort)
	}
	if r := sentWith("off"); r.Effort != "" || !r.NoThinking || r.ThinkingTokens != 0 {
		t.Errorf("off: effort %q, off %v, thinking tokens %d", r.Effort, r.NoThinking, r.ThinkingTokens)
	}
}
