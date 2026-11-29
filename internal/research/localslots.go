package research

import (
	"context"

	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// InResearch reports whether a chat's turns are research's: a research
// task's own chat, where its plan and its report are written, or the chat
// of one of its parts. It is turn.Options.ResearchChat (P8-10), so those
// turns share the person's research.local_slots on the local machine.
//
// A chat whose mark cannot be read counts as not research's: live chat is
// never held to research's slots, and a research turn counted as live
// costs at most one call over the limit.
func InResearch(ctx context.Context, s *tenant.Store, chatID string) bool {
	var yes bool
	err := s.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM research WHERE work_chat_id = ?)
		OR EXISTS (SELECT 1 FROM subagents p JOIN research r ON p.chat_id = r.work_chat_id WHERE p.work_chat_id = ?)`,
		chatID, chatID).Scan(&yes)
	return err == nil && yes
}
