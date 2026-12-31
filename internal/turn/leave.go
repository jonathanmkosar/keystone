package turn

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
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
// (expired, stopped) and a standing row are not answers. The person's "For
// this task" on another call's card writes such a row too (giveLeave), so
// a chat may hold several.
func (r *Runner) leaveFor(ctx context.Context, s *tenant.Store, t row) approval.Leave {
	lasts, err := time.ParseDuration(r.setting(ctx, s, leave.KeyLasts))
	if err != nil || lasts <= 0 {
		return approval.Leave{}
	}
	rows, err := s.DB().QueryContext(ctx, `SELECT input, decided_at, call_id FROM tool_approvals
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
		var input, decided, callID string
		if rows.Scan(&input, &decided, &callID) != nil || !leaveFresh(decided, lasts, now) {
			continue
		}
		var given []string
		if strings.HasPrefix(callID, leaveCallPrefix) {
			given = leave.Given([]byte(input)) // the turn wrote it, from a card's own tools (giveLeave)
		} else if sc, err := leave.Read([]byte(input)); err == nil {
			given = sc.Tools
		}
		if len(given) == 0 {
			continue
		}
		if newest == nil {
			newest = []byte(input)
		}
		names = append(names, given...)
	}
	if newest == nil || rows.Err() != nil {
		return approval.Leave{}
	}
	return approval.GaveLeave(approval.Answer{Tool: leave.Name, Input: newest, Approved: true}, names)
}

// maxLeaves is how many of a chat's newest answers are read for its leave.
const maxLeaves = 20

// offerLeave marks a card as one the person may answer for the task, and
// says what that answer would cover: every tool of the call's connector,
// or the call's tool alone when it is no connector's. A call that reaches
// other people is never offered it, nor is the asking for a leave, nor
// get_location, whose card has its own answers, nor anything while a
// leave lasts no time. A card that cannot be marked is
// the card it was.
func (r *Runner) offerLeave(ctx context.Context, s *tenant.Store, t row, a approvalRow, name string, reason approval.Reason) approvalRow {
	lasts, err := time.ParseDuration(r.setting(ctx, s, leave.KeyLasts))
	if err != nil || lasts <= 0 || name == leave.Name || name == ToolGetLocation || asksEveryTime(name) || (reason != approval.ReasonOutside && reason != approval.ReasonPolicy) {
		return a
	}
	names, what := r.cardTools(ctx, s, t, name)
	words := "Skip the review: " + what + " without asking in this chat for the next " + leaveSpan(lasts) + ", whatever it does. What reaches other people you did not name, and what moves money, still asks."
	tools := strings.Join(names, " ")
	if _, err := s.DB().ExecContext(ctx, "UPDATE tool_approvals SET leave_tools = ?, leave_words = ? WHERE id = ?", tools, words, a.ID); err != nil {
		r.logf("turns: %s turn %s: offering a leave on the card of %s: %v", t.requestID, t.ID, name, err)
		return a
	}
	a.leaveTools, a.TaskLeave = tools, words
	return a
}

// cardTools are the tools one answer on a call's card may cover, and how
// the card says it: every tool of the call's connector, as Keystone's own
// record of the connector lists them, or the call's tool alone when it is
// no connector's. Nothing a model or a tool's result said is read.
func (r *Runner) cardTools(ctx context.Context, s *tenant.Store, t row, name string) (names []string, what string) {
	names, what = []string{name}, name+" runs"
	if _, ok := t.connectorTool(name); ok && r.o.Connectors != nil {
		if label, all := r.o.Connectors.Family(ctx, s, name); len(all) > 0 {
			names, what = all, "every tool of "+label+" runs"
		}
	}
	return names, what
}

// leaveSpan says how long a leave lasts in plain words.
func leaveSpan(d time.Duration) string {
	switch {
	case d >= time.Hour && d%time.Hour == 0:
		if d == time.Hour {
			return "1 hour"
		}
		return strconv.Itoa(int(d/time.Hour)) + " hours"
	case d >= time.Minute:
		return strconv.Itoa(int(d/time.Minute)) + " minutes"
	}
	return strconv.Itoa(int(d/time.Second)) + " seconds"
}

// giveLeave records the person's "For this task" on a card: an approved
// allow_task row for the tools the card named, decided by the person, in
// the card's turn. It is the same kind of row their answer to an
// allow_task card leaves, so leaveFor reads it and the rule learns
// nothing new. The row is used as it is written: it stands for no call
// that waits.
func (r *Runner) giveLeave(ctx context.Context, s *tenant.Store, a approvalRow, requestID string) (Approval, error) {
	lasts, err := time.ParseDuration(r.setting(ctx, s, leave.KeyLasts))
	if err != nil || lasts <= 0 {
		return Approval{}, errors.New("a leave for a task is switched off")
	}
	input, err := json.Marshal(map[string]any{"task": "The task in this chat", "tools": strings.Fields(a.leaveTools)})
	if err != nil {
		return Approval{}, err
	}
	if len(leave.Given(input)) == 0 {
		return Approval{}, errors.New("the card names no tool a leave can cover")
	}
	id, err := newID()
	if err != nil {
		return Approval{}, err
	}
	now := stamp()
	_, err = s.DB().ExecContext(ctx, `INSERT INTO tool_approvals(id, turn_id, chat_id, step, message_id, call_id, tool, input, summary, reason, why, status, asked_at, decided_at, decided_by, decided_request, used_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(turn_id, message_id, call_id) DO NOTHING`,
		id, a.TurnID, a.ChatID, a.step, a.messageID, leaveCallPrefix+a.CallID, leave.Name, string(input), a.TaskLeave, string(approval.ReasonPolicy),
		"You answered “For this task” on the card of "+a.Tool+".", ApprovalApproved, now, now, api.ActorPerson, requestID, now)
	if err != nil {
		return Approval{}, err
	}
	got, err := getApproval(ctx, s, a.TurnID, id)
	if err != nil {
		return Approval{}, err
	}
	return got.Approval, emitOne(s, a.TurnID, EventApproval, got.Approval)
}

// leaveCallPrefix starts the call id of a leave given on a call's card. No
// tool call has such an id, so the row is never taken for a call's own
// answer, and leaveFor knows the turn wrote it.
const leaveCallPrefix = "task:"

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
