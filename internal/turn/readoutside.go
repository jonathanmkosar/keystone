package turn

import (
	"context"
	"encoding/json"

	"keystone/internal/knowledge/recall"
	"keystone/internal/tenant"
)

// ChatReadOutside reports whether a chat has read outside content, as a
// turn of the chat reads it before a step (readOutside): a tool call that
// brought it, a carry that marked the chat, or recall that gave the chat a
// source from the knowledge store. It needs no runner, for a caller that
// weighs two chats (decision 1084: a task's read_artifact reads the chat it
// came from only when that chat has read nothing from outside the reading
// chat has not). Anything that cannot be read counts as read.
func ChatReadOutside(ctx context.Context, s *tenant.Store, chatID string) bool {
	var n int
	if err := s.DB().QueryRowContext(ctx, "SELECT count(*) FROM tool_outside WHERE chat_id = ?", chatID).Scan(&n); err != nil || n > 0 {
		return true
	}
	rows, err := s.DB().QueryContext(ctx, "SELECT record FROM turn_recall WHERE chat_id = ? AND record <> ''", chatID)
	if err != nil {
		return true
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		var rec recall.Record
		if rows.Scan(&raw) != nil || json.Unmarshal([]byte(raw), &rec) != nil || recalledSource(rec) {
			return true
		}
	}
	return rows.Err() != nil
}
