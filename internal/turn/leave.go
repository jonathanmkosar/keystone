package turn

import (
	"context"
	"time"

	"keystone/internal/api"
	"keystone/internal/tenant"
	"keystone/internal/tools/approval"
	"keystone/internal/tools/browser"
	"keystone/internal/tools/browser/guard"
	"keystone/internal/tools/leave"
)

// Leave for a task (P10-23, decision 1043): the person's own answer to an
// allow_task card lets the calls it named run without asking again, for a
// while, in that chat. docs/architecture/task-leave.md describes it.

// leaveFor reads the chat's newest leave: the allow_task card the person
// themselves approved, if it was answered within agents.task_leave_lasts.
// Anything that does not read gives no leave, and every call asks as before.
//
// Only a row a person settled through the approval route counts: its
// status is approved and it was decided by the person. A row Keystone
// settled (expired, stopped) and a standing row are not answers.
func (r *Runner) leaveFor(ctx context.Context, s *tenant.Store, t row) approval.Leave {
	lasts, err := time.ParseDuration(r.setting(ctx, s, leave.KeyLasts))
	if err != nil || lasts <= 0 {
		return approval.Leave{}
	}
	var input, decided string
	err = s.DB().QueryRowContext(ctx, `SELECT input, decided_at FROM tool_approvals
		WHERE chat_id = ? AND tool = ? AND status = ? AND decided_by = ?
		ORDER BY decided_at DESC LIMIT 1`, t.ChatID, leave.Name, ApprovalApproved, api.ActorPerson).Scan(&input, &decided)
	if err != nil {
		return approval.Leave{}
	}
	if !leaveFresh(decided, lasts, time.Now()) {
		return approval.Leave{}
	}
	sc, err := leave.Read([]byte(input))
	if err != nil {
		return approval.Leave{}
	}
	return approval.GaveLeave(approval.Answer{Tool: leave.Name, Input: []byte(input), Approved: true}, sc.Tools, sc.Sites)
}

// grave says a call is one no leave covers: a payment, and a click or a
// typing the browser's guard did not judge as plain work on a signed-in
// site. That leaves out a button whose words buy, send, post or delete,
// any typing of personal data, an element that could not be read, and
// every click and typing of a person who switched Browse freely off, since
// nothing is judged for them.
func grave(name string, look browser.Look) bool {
	switch name {
	case browser.PayName:
		return true
	case browser.ClickName, browser.TypeName:
		return !look.Browses && look.Kind != guard.AskSignedIn
	}
	return false
}

// leaveFresh says whether an answer given at decided still stands at now:
// it reads, it is not from the future, and it is no older than lasts.
func leaveFresh(decided string, lasts time.Duration, now time.Time) bool {
	at, err := time.Parse(timeLayout, decided)
	if err != nil || lasts <= 0 {
		return false
	}
	age := now.Sub(at)
	return age >= 0 && age <= lasts
}
