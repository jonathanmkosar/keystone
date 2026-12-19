package turn

import (
	"context"
	"encoding/json"
	"errors"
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

// leaveFor reads the chat's leave: every allow_task answer the person
// themselves gave within agents.task_leave_lasts, each for its own time,
// taken together. Anything that does not read gives no leave, and every
// call asks as before.
//
// Only a row a person settled through an approval route counts: its status
// is approved and it was decided by the person. A row Keystone settled
// (expired, stopped) and a standing row are not answers. Since P10-29 the
// person's "Yes, and for this task" on a signed-in site's card writes such
// a row too (giveLeave), so a chat may hold several.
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
	var names, sites []string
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
		names, sites = append(names, sc.Tools...), append(sites, sc.Sites...)
	}
	if newest == nil || rows.Err() != nil {
		return approval.Leave{}
	}
	return approval.GaveLeave(approval.Answer{Tool: leave.Name, Input: newest, Approved: true}, names, sites)
}

// maxLeaves is how many of a chat's newest answers are read for its leave.
const maxLeaves = 20

// offerLeave marks a card as one the person may answer for the task: a
// plain click or typing on a signed-in site, while a leave lasts at all. A
// card that cannot be marked is the card it was.
func (r *Runner) offerLeave(ctx context.Context, s *tenant.Store, t row, a approvalRow, site string) approvalRow {
	lasts, err := time.ParseDuration(r.setting(ctx, s, leave.KeyLasts))
	if err != nil || lasts <= 0 || site == "" {
		return a
	}
	if _, err := s.DB().ExecContext(ctx, "UPDATE tool_approvals SET leave_site = ? WHERE id = ?", site, a.ID); err != nil {
		r.logf("turns: %s turn %s: offering a leave for %s on a card: %v", t.requestID, t.ID, site, err)
		return a
	}
	a.LeaveSite = site
	return a
}

// giveLeave records the person's "Yes, and for this task" on a card: an
// approved allow_task row for the card's site, decided by the person, in
// the card's turn. It is the same row their answer to an allow_task card
// leaves, so leaveFor reads it and nothing else learns a new rule. The row
// is used as it is written: it stands for no call that waits.
func (r *Runner) giveLeave(ctx context.Context, s *tenant.Store, a approvalRow, requestID string) (Approval, error) {
	lasts, err := time.ParseDuration(r.setting(ctx, s, leave.KeyLasts))
	if err != nil || lasts <= 0 {
		return Approval{}, errors.New("a leave for a task is switched off")
	}
	input, err := json.Marshal(map[string]any{"task": "Work on " + a.LeaveSite, "sites": []string{a.LeaveSite}})
	if err != nil {
		return Approval{}, err
	}
	sc, err := leave.Read(input)
	if err != nil {
		return Approval{}, err
	}
	id, err := newID()
	if err != nil {
		return Approval{}, err
	}
	now := stamp()
	_, err = s.DB().ExecContext(ctx, `INSERT INTO tool_approvals(id, turn_id, chat_id, step, message_id, call_id, tool, input, summary, reason, why, status, asked_at, decided_at, decided_by, decided_request, used_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(turn_id, message_id, call_id) DO NOTHING`,
		id, a.TurnID, a.ChatID, a.step, a.messageID, leaveCallID(a.CallID), leave.Name, string(input), leave.Card(sc, lasts), string(approval.ReasonPolicy),
		"You answered “Yes, and for this task” on a card for "+a.LeaveSite+".", ApprovalApproved, now, now, api.ActorPerson, requestID, now)
	if err != nil {
		return Approval{}, err
	}
	got, err := getApproval(ctx, s, a.TurnID, id)
	if err != nil {
		return Approval{}, err
	}
	return got.Approval, emitOne(s, a.TurnID, EventApproval, got.Approval)
}

// leaveCallID names the row of a leave given on a call's card. No tool
// call has such an id, so the row is never taken for a call's own answer.
func leaveCallID(callID string) string { return "task:" + callID }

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
