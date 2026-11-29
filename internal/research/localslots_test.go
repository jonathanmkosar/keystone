package research

import (
	"context"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// P8-10: a research task's own chat and its parts' chats are research's,
// so their turns share the person's local slots; the chat it was started
// from, another chat and another person's are not.
func TestInResearch(t *testing.T) {
	g := newRig(t, museumPages)
	sv := g.serve(museumModel())
	chatID := sv.newChat(g.test.ID)
	other := sv.newChat(g.test.ID)

	started := sv.start(g.test.ID, chatID, StartBody{Question: museumQuestion})
	got := sv.ends(g.test.ID, chatID, started.ID)
	if got.Status != StatusDone || len(got.Parts) != 2 {
		t.Fatalf("the research task ended as %+v", got)
	}
	ctx := context.Background()
	g.with(g.test.ID, func(s *tenant.Store) {
		for i, id := range []string{got.WorkChatID, got.Parts[0].WorkChatID, got.Parts[1].WorkChatID} {
			if !InResearch(ctx, s, id) {
				t.Errorf("chat %d of the research task is not research's", i+1)
			}
		}
		for _, id := range []string{chatID, other, "no-such-chat"} {
			if InResearch(ctx, s, id) {
				t.Errorf("the chat %s is counted as research's", id)
			}
		}
	})
	g.with(g.ordinary.ID, func(s *tenant.Store) {
		if InResearch(ctx, s, got.WorkChatID) {
			t.Errorf("another person's store counts the task's chat as research's")
		}
	})
}
