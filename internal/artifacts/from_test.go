package artifacts

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"keystone/internal/knowledge/recall"
	"keystone/internal/tenant"
	"keystone/internal/tools"
)

// fromOptions are the test options with Options.From answering one work
// chat with its source chat, as internal/app answers a task's chat.
func fromOptions(work, from string, refused *string) Options {
	o := testOptions()
	o.From = func(ctx context.Context, s *tenant.Store, chatID string) (string, string) {
		if chatID != work {
			return "", ""
		}
		return from, *refused
	}
	return o
}

func readIn(t *testing.T, reg *tools.Registry, s *tenant.Store, chatID string, args any) (string, bool) {
	t.Helper()
	raw, _ := json.Marshal(args)
	res := reg.Run(context.Background(), tools.Call{Store: s, RequestID: "req-read", Actor: "person", ChatID: chatID, ID: "call-read", Name: ReadName, Input: raw})
	return resultText(res), res.Block.IsError
}

// Decision 1084: a background task's chat, or a scheduled run's, reads the
// artifacts of the chat it came from, by id or by title, and lists them;
// it changes none of them; and no other chat's are reached, nor another
// person's.
func TestATasksChatReadsTheArtifactsOfTheChatItCameFrom(t *testing.T) {
	_, s, other := stores(t)
	from, work, stranger := newChat(t, s), newChat(t, s), newChat(t, s)
	runbook := mustCreate(t, s, from, Draft{Type: KindMarkdown, Title: "Harbour runbook", Content: "Check the tide, then the ferry."})
	elsewhere := mustCreate(t, s, stranger, Draft{Type: KindMarkdown, Title: "Other notes", Content: "Not for the task."})
	refused := ""
	reg := tools.New()
	if err := Add(reg, fromOptions(work, from, &refused)); err != nil {
		t.Fatal(err)
	}

	list, isErr := readIn(t, reg, s, work, map[string]any{})
	if isErr || !strings.Contains(list, "This chat has no artifacts.") || !strings.Contains(list, "the chat this task came from") || !strings.Contains(list, "artifact "+runbook.ID) {
		t.Fatalf("read_artifact's list in the task's chat is %q", list)
	}
	if strings.Contains(list, elsewhere.ID) {
		t.Errorf("the list names an artifact of a chat the task did not come from: %q", list)
	}
	for _, ref := range []string{runbook.ID, "harbour RUNBOOK"} {
		got, isErr := readIn(t, reg, s, work, map[string]any{"artifact_id": ref})
		if isErr || !strings.Contains(got, "Check the tide, then the ferry.") || !strings.Contains(got, "cannot be changed from here") {
			t.Errorf("read_artifact of %q in the task's chat gave %q", ref, got)
		}
	}
	if got, isErr := readIn(t, reg, s, work, map[string]any{"artifact_id": elsewhere.ID}); !isErr || !strings.Contains(got, "no such artifact in this chat") {
		t.Errorf("read_artifact of another chat's artifact gave %q", got)
	}
	// The chat it came from does not read the task's chat's way round, and
	// a chat that is no task's reads only its own.
	if got, _ := readIn(t, reg, s, stranger, map[string]any{"artifact_id": runbook.ID}); !strings.Contains(got, "no such artifact in this chat") {
		t.Errorf("a chat that is no task's read another chat's artifact: %q", got)
	}
	// update_artifact changes only its own chat's.
	raw, _ := json.Marshal(map[string]string{"artifact_id": runbook.ID, "old_text": "tide", "new_text": "wind"})
	res := reg.Run(context.Background(), tools.Call{Store: s, RequestID: "req-up", Actor: "person", ChatID: work, ID: "call-up", Name: UpdateName, Input: raw})
	if !res.Block.IsError {
		t.Errorf("update_artifact changed the chat it came from's artifact: %q", resultText(res))
	}
	// Another person's store has no such chat or artifact: the same ids
	// reach nothing there.
	if got, isErr := readIn(t, reg, other, work, map[string]any{"artifact_id": runbook.ID}); !isErr || strings.Contains(got, "Check the tide") {
		t.Errorf("another person's turn read the artifact: %q", got)
	}

	// While the chat it came from may not be read, it says why, and gives
	// nothing.
	refused = "that chat has read outside content since this task began, and this chat has not"
	if got, isErr := readIn(t, reg, s, work, map[string]any{"artifact_id": runbook.ID}); !isErr || !strings.Contains(got, refused) || strings.Contains(got, "Check the tide") {
		t.Errorf("a refused read gave %q", got)
	}
	if got, _ := readIn(t, reg, s, work, map[string]any{}); strings.Contains(got, runbook.ID) || !strings.Contains(got, "cannot be read now") {
		t.Errorf("a refused list gave %q", got)
	}
}

// An artifact of the chat a task came from that holds sensitive content is
// given only into a chat that is held for it too (fixed rule 3).
func TestASensitiveArtifactIsReadOnlyIntoAHeldChat(t *testing.T) {
	_, s, _ := stores(t)
	ctx := context.Background()
	from, work := newChat(t, s), newChat(t, s)
	ledger := mustCreate(t, s, from, Draft{Type: KindMarkdown, Title: "Ledger", Content: "sensitive figures"})
	hold := func(turnID, chatID string) {
		if _, err := s.DB().Exec("INSERT INTO turns(id, chat_id, status, request_id, actor, input, created_at) VALUES(?, ?, 'done', 'req', 'person', '{}', '2026-12-20T10:00:00.000Z')", turnID, chatID); err != nil {
			t.Fatal(err)
		}
		if err := recall.Hold(ctx, s, turnID, chatID); err != nil {
			t.Fatal(err)
		}
	}
	hold("turn-from", from)
	refused := ""
	reg := tools.New()
	if err := Add(reg, fromOptions(work, from, &refused)); err != nil {
		t.Fatal(err)
	}
	if got, isErr := readIn(t, reg, s, work, map[string]any{"artifact_id": ledger.ID}); !isErr || strings.Contains(got, "sensitive figures") {
		t.Errorf("a sensitive artifact was read into a chat that is not held: %q", got)
	}
	if got, _ := readIn(t, reg, s, work, map[string]any{}); strings.Contains(got, ledger.ID) || !strings.Contains(got, "1 more are left out") {
		t.Errorf("the list in a chat that is not held gave %q", got)
	}
	hold("turn-work", work)
	if got, isErr := readIn(t, reg, s, work, map[string]any{"artifact_id": ledger.ID}); isErr || !strings.Contains(got, "sensitive figures") {
		t.Errorf("a sensitive artifact was not read into a held chat: %q", got)
	}
}
