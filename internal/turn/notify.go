package turn

import (
	"time"

	"keystone/internal/api"
	"keystone/internal/notify"
	"keystone/internal/tenant"
)

// Notices on the phone (P22-04, internal/notify): the turn runner tells
// Options.Notify of a card that waits for the person and of a reply to the
// person's own message that ended. Whether a notice goes, and what it
// says, is the notifier's: this file only says what happened, in which
// chat, and whether a screen was reading the turn as it streamed.

// noticeCard tells of a step whose cards wait for the person's answer.
func (r *Runner) noticeCard(s *tenant.Store, t row) {
	if r.o.Notify == nil {
		return
	}
	watched := r.readers(s.TenantID()+"/"+t.ID) > 0
	r.o.Notify(s, notify.Event{Kind: notify.KindApproval, ChatID: t.ChatID, RequestID: t.requestID, Watched: watched})
}

// noticeReply tells of a reply that ended. Only a turn the person sent
// themselves through a route counts (turns.sent_by, review.go): a task's
// rounds run as the person too, but end in their own way, and a task tells
// of its result when it is delivered.
func (r *Runner) noticeReply(s *tenant.Store, t row, status string, watched bool) {
	if r.o.Notify == nil || status != StatusDone || t.actor != api.ActorPerson {
		return
	}
	var by string
	if err := s.DB().QueryRow("SELECT sent_by FROM turns WHERE id = ?", t.ID).Scan(&by); err != nil || by != sentByPerson {
		return
	}
	r.o.Notify(s, notify.Event{Kind: notify.KindReply, ChatID: t.ChatID, RequestID: t.requestID, Watched: watched, Took: time.Since(t.Created)})
}
