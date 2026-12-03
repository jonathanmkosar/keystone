package turn

import (
	"context"
	"strings"

	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// The chat a sub-agent's chat was started from (decision 1015), so the
// side menu can put a sub-agent's chat under the chat that started it and
// not in a row of its own. A sub-agent works in a chat of its own
// (internal/subagents, decision 0480), and its row names both chats:
// chat_id, the one it was started from, and work_chat_id, its own. A
// research task's parts are sub-agents of the task's own chat, so they
// read the same way. Nothing is kept for this: it is read from the
// subagents table, which this file changes nothing in, as the table of
// every chat reads it (manage.go).

// parentsOf returns, for each of the chats that is a sub-agent's own, the
// chat that sub-agent was started from. A chat no sub-agent works in is
// absent, and so is one whose starting chat is gone. It reads the store it
// is handed and no other, so one person's chats never name another's.
func parentsOf(ctx context.Context, s *tenant.Store, chatIDs []string) (map[string]string, error) {
	out := map[string]string{}
	if len(chatIDs) == 0 {
		return out, nil
	}
	args := make([]any, len(chatIDs))
	for i, id := range chatIDs {
		args[i] = id
	}
	rows, err := s.DB().QueryContext(ctx, `SELECT a.work_chat_id, a.chat_id FROM subagents a
		JOIN chats p ON p.id = a.chat_id
		WHERE a.work_chat_id <> a.chat_id AND a.work_chat_id IN (?`+strings.Repeat(", ?", len(chatIDs)-1)+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var own, parent string
		if err := rows.Scan(&own, &parent); err != nil {
			return nil, err
		}
		out[own] = parent
	}
	return out, rows.Err()
}

// withParents gives each chat that is a sub-agent's own the chat it was
// started from. One that cannot be read is left out and logged: the list
// is not failed for it, and the side menu then shows the chat in a row of
// its own, as it did before.
func (r *Runner) withParents(ctx context.Context, s *tenant.Store, chats []Chat) {
	ids := make([]string, len(chats))
	for i, c := range chats {
		ids[i] = c.ID
	}
	parents, err := parentsOf(ctx, s, ids)
	if err != nil {
		r.logf("turns: reading which chats are sub-agents' of tenant %s, so the list names no parent: %v", s.TenantID(), err)
		return
	}
	for i := range chats {
		chats[i].ParentChatID = parents[chats[i].ID]
	}
}
