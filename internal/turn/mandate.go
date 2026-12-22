package turn

import (
	"context"
	"encoding/json"
	"strings"

	"keystone/internal/chat"
	"keystone/internal/seam"
	"keystone/internal/tenant"
)

// What a chat that no message of the person's began was asked to do
// (decision 1090). A background task, a scheduled run and a sub-agent work
// in chats of their own, whose first message code sent. The review of a
// step (review.go) judges by what the person asked, and in those chats that
// is the task they gave or agreed to, and what they wrote in the chat it
// came from. Before this no such step was reviewed, so every one of a tool
// set to always asked once the run had read a page, and a run with nobody
// there to answer stopped.

// AskedFor says where what a chat was asked to do is kept.
type AskedFor struct {
	// Task is the task's own words, when the person gave them or agreed to
	// them, and empty otherwise.
	Task string
	// FromChat is the chat the task was started from, and Before when: what
	// the person wrote there until then is theirs. Empty for a run with no
	// such chat.
	FromChat, Before string
	// ParentTurn is, for a sub-agent's chat, the turn that started it, in
	// ParentChat. Its
	// steps are judged by what that turn was asked, and not by the part's
	// words, which the parent's model wrote.
	ParentChat, ParentTurn string
}

// most of the person's messages read from the chat a task was started from.
// The review keeps the newest that fit its own setting.
const askedMessagesMost = 60

// askedOf gathers what the person asked for the review of a turn's step:
// their own words, and the task when the chat works on one. ok is false for
// a turn that is not reviewed at all.
func (r *Runner) askedOf(ctx context.Context, s *tenant.Store, t row) (said []string, task string, ok bool) {
	if r.o.AskedFor == nil {
		said, ok = r.personSaid(ctx, s, t)
		return said, "", ok
	}
	a, has := r.o.AskedFor(ctx, s, t.ChatID)
	switch {
	case !has:
		said, ok = r.personSaid(ctx, s, t)
		return said, "", ok
	case r.o.ResearchChat != nil && r.o.ResearchChat(ctx, s, t.ChatID):
		return nil, "", false // research's chat
	case a.ParentTurn != "":
		parent, err := getTurn(ctx, s, a.ParentChat, a.ParentTurn)
		if err != nil || parent.ChatID == t.ChatID {
			r.logf("turns: %s turn %s: reading the turn that started a sub-agent, so its steps are not reviewed: %v", t.requestID, t.ID, err)
			return nil, "", false
		}
		return r.askedOf(ctx, s, parent)
	case r.o.SkipMemory != nil && r.o.SkipMemory(ctx, s, t.ChatID):
		return nil, "", false // a wiki job's chat
	}
	if a.FromChat != "" && a.FromChat != t.ChatID {
		words, err := personWroteIn(ctx, s, a.FromChat, a.Before)
		if err != nil {
			r.logf("turns: %s turn %s: reading what the person wrote where its task was started: %v", t.requestID, t.ID, err)
		}
		said = append(said, words...)
	}
	words, err := personWroteIn(ctx, s, t.ChatID, "")
	if err != nil {
		r.logf("turns: %s turn %s: reading what the person wrote in the task's chat: %v", t.requestID, t.ID, err)
	}
	said = append(said, words...)
	task = strings.TrimSpace(a.Task)
	return said, task, task != "" || len(said) > 0
}

// personWroteIn returns what the person typed in a chat, oldest first, up to
// a time when one is given: the messages of the turns they sent themselves
// (sentByPerson), and only their text.
func personWroteIn(ctx context.Context, s *tenant.Store, chatID, before string) ([]string, error) {
	if before == "" {
		before = "9"
	}
	// The first message of each turn they sent, and what they sent while a
	// turn worked (steer.go).
	rows, err := s.DB().QueryContext(ctx, `SELECT id FROM (
			SELECT user_message_id AS id, created_at FROM turns WHERE chat_id = ?1 AND sent_by = ?2 AND user_message_id > 0
			UNION ALL SELECT message_id, created_at FROM turn_steers WHERE chat_id = ?1 AND message_id > 0)
		WHERE created_at <= ?3 ORDER BY created_at DESC, id DESC LIMIT ?4`,
		chatID, sentByPerson, before, askedMessagesMost)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []string
	for i := len(ids) - 1; i >= 0; i-- {
		m, err := chat.GetMessage(s, chatID, ids[i])
		if err != nil {
			return out, err
		}
		if words := typed(m); words != "" {
			out = append(out, words)
		}
	}
	return out, nil
}

// typed is the text of a message the person wrote. It is empty for one that
// holds a tool's results, which are kept as user messages too.
func typed(m chat.Message) string {
	if m.Role != seam.RoleUser {
		return ""
	}
	var words []string
	for _, b := range m.Blocks {
		switch b.Type {
		case seam.BlockToolResult:
			return ""
		case seam.BlockText:
			if strings.TrimSpace(b.Text) != "" {
				words = append(words, b.Text)
			}
		}
	}
	return strings.Join(words, "\n")
}

// Agreed says whether the person stood behind the words a model gave a tool
// in a chat: the call of that tool whose input has text under field. found
// is false when there is no such call. With no chat named it is the newest
// such call of any chat. They did when they answered its card,
// when Keystone's review cleared it, or when it ran under their always in a
// chat that had read nothing from outside. A call that ran under a leave
// after outside content is none of these: what the chat read may have
// written it. Anything that cannot be read is not agreed.
func Agreed(ctx context.Context, s *tenant.Store, chatID, tool, field, text string) (found, agreed bool) {
	rows, err := s.DB().QueryContext(ctx, "SELECT chat_id, input, status, review, asked_at FROM tool_approvals WHERE (?1 = '' OR chat_id = ?1) AND tool = ?2 ORDER BY asked_at DESC", chatID, tool)
	if err != nil {
		return true, false
	}
	var status, review, at string
	for !found && rows.Next() {
		var input string
		if err := rows.Scan(&chatID, &input, &status, &review, &at); err != nil {
			rows.Close()
			return true, false
		}
		args := map[string]any{}
		if json.Unmarshal([]byte(input), &args) != nil {
			continue
		}
		given, _ := args[field].(string)
		found = strings.TrimSpace(given) == strings.TrimSpace(text)
	}
	rows.Close()
	switch {
	case rows.Err() != nil:
		return true, false
	case !found:
		return false, false
	case status == ApprovalApproved || review == reviewCleared:
		return true, true
	case status != approvalStanding:
		return true, false
	}
	var outside int
	if err := s.DB().QueryRowContext(ctx, `SELECT (SELECT count(*) FROM tool_outside WHERE chat_id = ?1 AND at <= ?2)
		+ (SELECT count(*) FROM turn_recall WHERE chat_id = ?1 AND record LIKE '%"source"%')`, chatID, at).Scan(&outside); err != nil {
		return true, false
	}
	return true, outside == 0
}
