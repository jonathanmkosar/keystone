package turn

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"keystone/internal/adapters"
	"keystone/internal/knowledge"
	"keystone/internal/knowledge/builtin"
	"keystone/internal/knowledge/memory"
	"keystone/internal/models"
	"keystone/internal/state"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
)

// The goals and promises of an exchange are asked for in the memory pass's
// own call and kept on the person's list, unconfirmed, with the day worked
// out by code (P22-07). Switched off, the call does not ask for them.
func TestTheMemoryPassNotesPromises(t *testing.T) {
	const answer = `{"facts": [], "goals": ["Learn to sail"], "promises": [{"owes": "me", "who": "Robin", "what": "send the lease", "by": "tomorrow"}]}`
	for _, on := range []string{"true", "false"} {
		g := newRig(t)
		g.addModels(houseModel)
		h := &heardBy{got: map[string][]string{}}
		g.extra = adapters.Set{models.AdapterChatCompletions: h.builder(answer, nil)}
		g.set(tenantsettings.Person, KeyTitleAuto, "false")
		g.set(tenantsettings.Person, knowledge.SettingAdapter, builtin.Name)
		g.set(tenantsettings.Person, SettingFromChats, on)
		sv := g.serveMemory()
		id := sv.newChat(g.ordinary.ID)
		body, _ := json.Marshal(SendBody{Text: "I told Robin I will send the lease tomorrow."})
		_, turnID, _ := sv.send(g.ordinary.ID, id, string(body))
		if p := waitPass(g, g.ordinary.ID, turnID); p.Status != memory.StatusDone {
			t.Fatalf("the pass ended as %+v", p)
		}
		calls := h.memoryCalls(houseModel.Name)
		if len(calls) != 1 || strings.Contains(calls[0], "promises") != (on == "true") {
			t.Errorf("listening %s, the pass asked %q", on, calls)
		}
		g.with(g.ordinary.ID, func(s *tenant.Store) {
			list, err := state.List(context.Background(), s, true, 10)
			if err != nil {
				t.Fatal(err)
			}
			if on == "false" {
				if len(list) != 0 {
					t.Errorf("listening off, it kept %+v", list)
				}
				return
			}
			if len(list) != 2 || list[0].Words != "send the lease" || list[0].Due == "" || list[0].ChatID != id || list[0].Confirmed || list[1].Kind != state.KindGoal {
				t.Errorf("it kept %+v", list)
			}
		})
	}
}
