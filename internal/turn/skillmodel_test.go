package turn

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"keystone/internal/adapters"
	"keystone/internal/knowledge/recall"
	"keystone/internal/models"
	"keystone/internal/seam"
	"keystone/internal/skills"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
)

// broken is a provider that refuses every call in a way no fallback chain
// moves on from.
type broken struct{ calls *atomic.Int32 }

func (p broken) Stream(_ context.Context, _ seam.Request, emit func(seam.Event) error) error {
	p.calls.Add(1)
	failure := &seam.Error{Kind: seam.ErrInvalid, Message: "there is no model of that name here"}
	if err := emit(seam.Event{Type: seam.EventError, Error: failure}); err != nil {
		return err
	}
	return failure
}

// A skill's own model does the work from the step after it is loaded. One
// that does not answer, is gone, may not be picked or may not read what the
// chat holds leaves the step to the chat's own model, and the chat's model
// never changes.
func TestASkillsWorkIsDoneOnItsOwnModel(t *testing.T) {
	g := newRig(t)
	house, paid, small := houseModel, paidModel, houseModel
	house.Capabilities, paid.Capabilities = []models.Capability{models.CapTools}, []models.Capability{models.CapTools}
	small.Name, small.Label = "house-plain", "House Plain" // cannot use tools
	housed := &stepper{say: func(_ int, req seam.Request) seam.Response {
		if _, results := lastWords(req); len(results) > 0 {
			return says("From the house.")
		}
		return asksWith(ToolLoadSkill, `{"name":"Tides"}`)
	}}
	works := &stepper{say: func(int, seam.Request) seam.Response { return says("From the paid model.") }}
	var paidCalls atomic.Int32
	var paidIs seam.Provider = works
	g.extra = adapters.Set{
		models.AdapterChatCompletions: func(models.Model, string) (seam.Provider, error) { return housed, nil },
		models.AdapterAnthropic: func(models.Model, string) (seam.Provider, error) {
			return counted{paidIs, &paidCalls}, nil
		},
	}
	g.addModels(house, paid, small)
	g.set(tenantsettings.Person, KeyTitleAuto, "false")
	sv := g.serveSkills(nil, nil)
	me := g.ordinary.ID

	var kept skills.Skill
	add := `{"name":"Tides","when":"For the tide table.","instructions":"Look it up.","model":`
	for _, bad := range []string{`"not-there"}`, `"house-plain"}`} {
		sv.call(me, "POST", "skills", add+bad, http.StatusBadRequest, nil)
	}
	sv.call(me, "POST", "skills", add+`"paid-large"}`, http.StatusCreated, &kept)
	if kept.Model != "paid-large" {
		t.Fatalf("kept as %+v", kept)
	}

	id := ""
	var requestID string
	ask := func() (said, by, chatOn string) {
		t.Helper()
		id = sv.newChat(me)
		body, _ := json.Marshal(SendBody{Text: "The tides, please.", Model: "house-small"})
		var events []event
		events, _, requestID = sv.send(me, id, string(body))
		if end := last(t, events); end.Status != StatusDone {
			t.Fatalf("the turn ended as %+v", end)
		}
		var got ChatReply
		sv.call(me, "GET", "chats/"+id, "", http.StatusOK, &got)
		m := got.Messages[len(got.Messages)-1]
		return seam.Text(seam.Message{Blocks: m.Blocks}), m.Model, sv.modelChoice(me, id).Model.Name
	}
	want := func(what, model string, calls int32) {
		t.Helper()
		paidCalls.Store(0)
		said, by, chatOn := ask()
		if by != model || chatOn != "house-small" || paidCalls.Load() != calls {
			t.Errorf("%s: %q was written by %s with %d paid calls, and the chat is on %s; want %s and %d, on house-small", what, said, by, paidCalls.Load(), chatOn, model, calls)
		}
	}
	want("it answers", "paid-large", 1)
	if got := oneResult(works.request(1)); !strings.Contains(got, "Look it up.") {
		t.Errorf("the skill's model was not given the skill: %q", got)
	}

	// Down, and refusing in a way the fallback chain stops at.
	paidIs = down{new(atomic.Int32)}
	want("it is down", "house-small", 1)
	if got := len(g.modelCalls(me, requestID)); got != 6 {
		t.Errorf("the audit log holds %d entries of the three calls, want 6", got)
	}
	paidIs = broken{new(atomic.Int32)}
	want("it refuses", "house-small", 1)
	paidIs = works

	// The admin does not let them pick it.
	g.adminSet(me, KeyAllowedModels, "house-small")
	want("not allowed", "house-small", 0)
	sv.call(me, "PATCH", "skills/"+kept.ID, `{"model":""}`, http.StatusOK, &kept)
	sv.call(me, "PATCH", "skills/"+kept.ID, `{"model":"paid-large"}`, http.StatusBadRequest, nil)
	g.adminSet(me, KeyAllowedModels, "")
	sv.call(me, "PATCH", "skills/"+kept.ID, `{"model":"paid-large"}`, http.StatusOK, &kept)

	// A chat that was sent sensitive content stays on the model in the house.
	id = sv.newChat(me)
	body, _ := json.Marshal(SendBody{Text: "The tides, please.", Model: "house-small"})
	_, turnID, _ := sv.send(me, id, string(body))
	g.with(me, func(s *tenant.Store) {
		if err := recall.Hold(context.Background(), s, turnID, id); err != nil {
			t.Fatal(err)
		}
	})
	paidCalls.Store(0)
	events, _, _ := sv.send(me, id, string(body))
	if end := last(t, events); end.Status != StatusDone || paidCalls.Load() != 0 {
		t.Errorf("a held chat ended as %+v, and the hosted model was called %d times", end, paidCalls.Load())
	}

	// Taken out of the registry, it stands in the skill and is passed over.
	g.with(me, func(s *tenant.Store) {
		if err := models.Remove(context.Background(), s, "paid-large"); err != nil {
			t.Fatal(err)
		}
	})
	want("gone", "house-small", 0)
	sv.call(me, "PATCH", "skills/"+kept.ID, `{"when":"For tides.","model":"paid-large"}`, http.StatusOK, &kept)
}
