package turn

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// A sub-agent's chat names the chat it was started from (decision 1015),
// wherever the routes return a chat. Every chat and word here is invented.

// listed asks for the person's list into a reply of its own: a reply read
// into twice keeps what the second answer leaves out.
func (sv *served) listed(tenantID string) []Chat {
	sv.g.t.Helper()
	var list ListReply
	sv.call(tenantID, "GET", "chats", "", http.StatusOK, &list)
	return list.Chats
}

// patched changes a chat and returns it as the call answered.
func (sv *served) patched(tenantID, id, body string) Chat {
	sv.g.t.Helper()
	var changed Chat
	sv.call(tenantID, "PATCH", "chats/"+id, body, http.StatusOK, &changed)
	return changed
}

// opened reads one chat.
func (sv *served) opened(tenantID, id string) Chat {
	sv.g.t.Helper()
	var one ChatReply
	sv.call(tenantID, "GET", "chats/"+id, "", http.StatusOK, &one)
	return one.Chat
}

func parentsIn(chats []Chat) map[string]string {
	out := map[string]string{}
	for _, c := range chats {
		if c.ParentChatID != "" {
			out[c.ID] = c.ParentChatID
		}
	}
	return out
}

func TestASubagentsChatNamesTheChatItWasStartedFrom(t *testing.T) {
	g := newRig(t)
	sv := g.serveManage(nil)
	var costs, quotes, rebates, boiler string
	g.with(g.test.ID, func(s *tenant.Store) {
		boiler = written(t, s, "Boiler service before winter", "When is a boiler serviced?", "Before the cold comes.")
		costs = written(t, s, "Heat pump costs", "What does a heat pump cost to run?", "Three helpers are looking.")
		quotes = written(t, s, "Sub-agent: Installer quotes", "Gather three invented quotes.", "Three quotes, gathered.")
		rebates = written(t, s, "Sub-agent: Rebates", "List the invented rebates.", "Two rebates, listed.")
		aSubagent(t, s, "sub-quotes", costs, quotes, "done")
		aSubagent(t, s, "sub-rebates", costs, rebates, "running")
	})
	// Another person, with a sub-agent's chat of their own.
	var theirs, theirHelper string
	g.with(g.ordinary.ID, func(s *tenant.Store) {
		theirs = written(t, s, "Compare savings accounts", "Which pays more?", "A helper is reading.")
		theirHelper = written(t, s, "Sub-agent: Rates", "Read the invented rates.", "Read.")
		aSubagent(t, s, "sub-rates", theirs, theirHelper, "done")
	})

	// The list: each sub-agent's chat names its parent, and no other chat
	// names one.
	got := parentsIn(sv.listed(g.test.ID))
	if len(got) != 2 || got[quotes] != costs || got[rebates] != costs {
		t.Fatalf("the list names the parents %v: the two sub-agents' chats should name %s and nothing else should name one", got, costs)
	}
	// A chat with no parent says nothing of one, rather than an empty name.
	var raw struct {
		Chats []map[string]json.RawMessage `json:"chats"`
	}
	sv.call(g.test.ID, "GET", "chats", "", http.StatusOK, &raw)
	for _, c := range raw.Chats {
		var id string
		if err := json.Unmarshal(c["id"], &id); err != nil {
			t.Fatal(err)
		}
		if _, has := c["parent_chat_id"]; has != (id == quotes || id == rebates) {
			t.Errorf("chat %s: parent_chat_id present is %v", id, has)
		}
	}

	// One person's list names only that person's chats.
	others := sv.listed(g.ordinary.ID)
	if got := parentsIn(others); len(got) != 1 || got[theirHelper] != theirs {
		t.Errorf("the other person's list names the parents %v, want only %s under %s", got, theirHelper, theirs)
	}
	for _, c := range others {
		if c.ID == costs || c.ID == quotes || c.ID == rebates || c.ParentChatID == costs {
			t.Errorf("the other person's list holds %+v, which is the first person's", c)
		}
	}
	sv.call(g.ordinary.ID, "GET", "chats/"+quotes, "", http.StatusNotFound, nil)

	// The chat read alone, and a chat as a rename and a pin answer, say it
	// too, so the page that puts the answer in its list keeps the chat under
	// its parent.
	if got := sv.opened(g.test.ID, quotes).ParentChatID; got != costs {
		t.Errorf("the sub-agent's chat read alone names the parent %q, want %s", got, costs)
	}
	if got := sv.opened(g.test.ID, costs).ParentChatID; got != "" {
		t.Errorf("the parent read alone names the parent %q", got)
	}
	if changed := sv.patched(g.test.ID, rebates, `{"title":"Federal and state rebates"}`); changed.ParentChatID != costs || changed.Title != "Federal and state rebates" {
		t.Errorf("the renamed chat reads %+v: it should keep its parent", changed)
	}
	if changed := sv.patched(g.test.ID, rebates, `{"starred":true}`); changed.ParentChatID != costs {
		t.Errorf("the pinned chat reads %+v: it should keep its parent", changed)
	}
	if changed := sv.patched(g.test.ID, boiler, `{"starred":true}`); changed.ParentChatID != "" {
		t.Errorf("a chat no sub-agent works in names the parent %q", changed.ParentChatID)
	}

	// An archived parent is left out of the list and is still the parent:
	// the page decides what it draws. A deleted parent takes its sub-agents'
	// rows with it, and their chats, which stay, name no parent.
	sv.patched(g.test.ID, costs, `{"archived":true}`)
	if got := parentsIn(sv.listed(g.test.ID)); got[quotes] != costs || got[rebates] != costs {
		t.Errorf("with the parent archived the list names %v", got)
	}
	g.with(g.test.ID, func(s *tenant.Store) { exec(t, s, "UPDATE subagents SET status = 'done' WHERE id = 'sub-rebates'") })
	sv.call(g.test.ID, "DELETE", "chats/"+costs, "", http.StatusOK, nil)
	left := sv.listed(g.test.ID)
	if got := parentsIn(left); len(got) != 0 {
		t.Errorf("with the parent deleted the list still names %v", got)
	}
	found := 0
	for _, c := range left {
		if c.ID == quotes || c.ID == rebates {
			found++
		}
	}
	if found != 2 {
		t.Errorf("the sub-agents' chats should stay when their parent is deleted: %d of 2 are listed", found)
	}
}

// parentsOf reads nothing for an empty list, answers only for the chats it
// is asked about, and leaves out a row whose own chat is the chat it was
// started from.
func TestParentsOfReadsOnlyWhatItIsAsked(t *testing.T) {
	g := newRig(t)
	g.with(g.test.ID, func(s *tenant.Store) {
		ctx := t.Context()
		got, err := parentsOf(ctx, s, nil)
		if err != nil || len(got) != 0 {
			t.Fatalf("no chats gave %v, %v", got, err)
		}
		garden := written(t, s, "Garden plan", "What grows in shade?", "Ferns.")
		helper := written(t, s, "Sub-agent: Ferns", "Name three ferns.", "Three ferns.")
		other := written(t, s, "Sub-agent: Moss", "Name three mosses.", "Three mosses.")
		aSubagent(t, s, "sub-ferns", garden, helper, "done")
		aSubagent(t, s, "sub-moss", garden, other, "done")
		aSubagent(t, s, "sub-self", garden, garden, "done")
		got, err = parentsOf(ctx, s, []string{garden, helper})
		if err != nil || len(got) != 1 || got[helper] != garden {
			t.Errorf("asked for two chats, parentsOf gave %v, %v: want only %s under %s", got, err, helper, garden)
		}
	})
}
