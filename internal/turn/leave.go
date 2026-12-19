package turn

import (
	"context"
	"time"

	"keystone/internal/api"
	"keystone/internal/tenant"
	"keystone/internal/tools/approval"
	"keystone/internal/tools/leave"
)

// Leave for a task (P10-23, decision 1043): the person's own answer to an
// allow_task card lets the calls it named run without asking again, for a
// while, in that chat. docs/architecture/task-leave.md describes it.

// leaveFor reads the chat's leave: every allow_task answer the person
// themselves gave within agents.task_leave_lasts, each for its own time,
// taken together. Anything that does not read gives no leave, and every
// call asks as before.
//
// Only a row a person settled through an approval route counts: its status
// is approved and it was decided by the person. A row Keystone settled
// (expired, stopped) and a standing row are not answers.
func (r *Runner) leaveFor(ctx context.Context, s *tenant.Store, t row) approval.Leave {
	lasts, err := time.ParseDuration(r.setting(ctx, s, leave.KeyLasts))
	if err != nil || lasts <= 0 {
		return approval.Leave{}
	}
	rows, err := s.DB().QueryContext(ctx, `SELECT input, decided_at FROM tool_approvals
		WHERE chat_id = ? AND tool = ? AND status = ? AND decided_by = ?
		ORDER BY decided_at DESC LIMIT ?`, t.ChatID, leave.Name, ApprovalApproved, api.ActorPerson, maxLeaves)
	if err != nil {
		return approval.Leave{}
	}
	defer rows.Close()
	var newest []byte
	var names []string
	now := time.Now()
	for rows.Next() {
		var input, decided string
		if rows.Scan(&input, &decided) != nil || !leaveFresh(decided, lasts, now) {
			continue
		}
		sc, err := leave.Read([]byte(input))
		if err != nil {
			continue
		}
		if newest == nil {
			newest = []byte(input)
		}
		names = append(names, sc.Tools...)
	}
	if newest == nil || rows.Err() != nil {
		return approval.Leave{}
	}
	return approval.GaveLeave(approval.Answer{Tool: leave.Name, Input: newest, Approved: true}, names)
}

// maxLeaves is how many of a chat's newest answers are read for its leave.
const maxLeaves = 20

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
