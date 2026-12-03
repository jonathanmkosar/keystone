package subagents

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/chat"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/unattended"
)

// The count of a person's sub-agents that have not ended (decision 1015),
// which the switch's route gives and the side menu shows on its Agents
// row. Every chat and word here is invented.

// Working counts the sub-agents that are waiting for a lane or at work, in
// every chat of the person's, and none that has ended, and none of anyone
// else's.
func TestWorkingCountsWhatHasNotEnded(t *testing.T) {
	g := newRig(t)
	ctx := context.Background()
	count := func(tenantID string) int {
		t.Helper()
		var n int
		g.with(tenantID, func(s *tenant.Store) {
			var err error
			if n, err = Working(ctx, s); err != nil {
				t.Fatal(err)
			}
		})
		return n
	}
	if n := count(g.test.ID); n != 0 {
		t.Fatalf("with no sub-agent, Working counts %d", n)
	}
	g.with(g.test.ID, func(s *tenant.Store) {
		for i, status := range []string{StatusQueued, StatusRunning, StatusRunning, StatusDone, StatusStopped, StatusFailed, StatusPaused} {
			from, err := chat.Create(s)
			if err != nil {
				t.Fatal(err)
			}
			own, err := chat.Create(s)
			if err != nil {
				t.Fatal(err)
			}
			id := "sub-" + string(rune('a'+i))
			if _, err := s.DB().Exec(`INSERT INTO subagents(id, chat_id, turn_id, call_id, position, work_chat_id, title, task, request_id, actor, budget_micros, max_steps, status, created_at)
				VALUES(?, ?, 'a-turn', 'a-call', 1, ?, 'An invented helper', 'Count the terns.', ?, 'person', 0, 1, ?, ?)`,
				id, from.ID, own.ID, "req-"+id, status, stamp()); err != nil {
				t.Fatal(err)
			}
		}
	})
	if n := count(g.test.ID); n != 3 {
		t.Errorf("Working counts %d: one waiting and two at work make 3, and the four that ended are not counted", n)
	}
	if n := count(g.ordinary.ID); n != 0 {
		t.Errorf("another person's count is %d: one person's sub-agents are not another's", n)
	}
}

// The switch's route gives the count while a sub-agent works, to the person
// whose it is and to no one else, and none once it has ended.
func TestTheSwitchsRouteCountsSubagentsAtWork(t *testing.T) {
	g := newRig(t)
	slow := &blocker{}
	sc, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	sub := func(ctx context.Context, task string, req seam.Request, emit func(seam.Event) error) error {
		if strings.Contains(task, "boats") {
			return slow.run(ctx, task, req, emit)
		}
		return say(emit, req.Model, "Counted the gulls.")
	}
	model := &director{brief: sc.Brief, done: "Back.", sub: sub,
		asks: map[string]toolCall{"Boats and gulls.": {ToolName, agentsInput(countTasks[0], countTasks[1])}}}
	sv := g.serve(model)
	read := func(tenantID string) unattended.SwitchReply {
		t.Helper()
		var out unattended.SwitchReply
		sv.call(tenantID, "GET", "agents", "", http.StatusOK, &out)
		return out
	}
	if got := read(g.test.ID); got.Subagents != 0 {
		t.Fatalf("before any sub-agent the switch reads %+v", got)
	}
	chatID := sv.newChat(g.test.ID)
	done := sv.sendAsync(g.test.ID, chatID, "Boats and gulls.")
	var boats Subagent
	g.waitFor("the gulls to be counted while the boats are under way", func() bool {
		subs := sv.subagents(g.test.ID, chatID)
		if len(subs) == 2 && subs[1].Status == StatusDone && slow.inFlight.Load() == 1 {
			boats = subs[0]
			return true
		}
		return false
	})
	if got := read(g.test.ID); got.Subagents != 1 || got.Working != 0 || got.Held != 0 {
		t.Errorf("with one sub-agent at work and one done the switch reads %+v: 1 sub-agent, and no run working or held, was expected", got)
	}
	if got := read(g.ordinary.ID); got.Subagents != 0 {
		t.Errorf("another person's switch reads %+v: it counts a sub-agent that is not theirs", got)
	}
	sv.call(g.test.ID, "POST", "chats/"+chatID+"/subagents/"+boats.ID+"/stop", "", http.StatusOK, nil)
	sv.wait(done, "the turn to end after the lane was stopped")
	if got := read(g.test.ID); got.Subagents != 0 {
		t.Errorf("once both have ended the switch reads %+v", got)
	}
}
