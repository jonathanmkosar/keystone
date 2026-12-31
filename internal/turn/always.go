package turn

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"keystone/internal/api"
	"keystone/internal/audit"
	"keystone/internal/tenant"
	"keystone/internal/tools/approval"
	"keystone/internal/tools/leave"
)

// One remembered answer on a card (P10-31, decision 1051). A card for a
// call may be answered "Always": the call runs, and the person's policy
// for the tools the card named is set to always, as if they had set each
// on the Approvals screen. From then on those tools run without asking in
// every chat; once a chat has read outside content, each of their steps is
// reviewed first (review.go), and one the review does not clear asks.
//
// It is the person's own answer on a card Keystone drew, through a route
// only their session calls. No tool sets a policy and no tool answers a
// card, so nothing the agent read can press it.

// offerAlways marks a card as one the person may answer for good, and says
// what that answer would set: every tool of the call's connector, or the
// call's tool alone when it is no connector's. The same cards as "For this
// task" carry it, whatever agents.task_leave_lasts says: never a call that
// reaches other people, the asking for a leave, get_location, whose card
// has its own answers, or propose_research. A card whose tools are all
// set to always already carries none: there is nothing left to set. A card
// that cannot be marked is the card it was.
func (r *Runner) offerAlways(ctx context.Context, s *tenant.Store, t row, a approvalRow, name string, reason approval.Reason, pols map[string]approval.Policy, polsOK bool) approvalRow {
	if !polsOK || name == leave.Name || name == ToolGetLocation || name == ProposeResearchTool || asksEveryTime(name) || (reason != approval.ReasonOutside && reason != approval.ReasonPolicy) {
		return a
	}
	all, what := r.cardTools(ctx, s, t, name)
	var names []string
	left := false
	for _, n := range all {
		if n == leave.Name || n == ProposeResearchTool || strings.ContainsAny(n, " \t\n") {
			continue // neither may be set to always (policies.go)
		}
		names = append(names, n)
		left = left || pols[n] != approval.Always
	}
	if !left {
		return a
	}
	after := "After a chat has read outside content, each step asks again."
	if r.setting(ctx, s, KeyStepReview) == StepReviewOn {
		after = "After a chat has read outside content, Keystone still checks each step against what you asked, and asks when it cannot tie one to it."
	}
	words := "Always: " + what + " without asking from now on, in every chat. " + after + " What reaches other people you did not name, and what moves money, still asks. Take it back in Settings, Approvals."
	tools := strings.Join(names, " ")
	if _, err := s.DB().ExecContext(ctx, "UPDATE tool_approvals SET always_tools = ?, always_words = ? WHERE id = ?", tools, words, a.ID); err != nil {
		r.logf("turns: %s turn %s: offering always on the card of %s: %v", t.requestID, t.ID, name, err)
		return a
	}
	a.alwaysTools, a.Always = tools, words
	return a
}

// decideAlways is the person's "Always" on a card: the call is approved,
// as approve does it, and each tool the card named is set to always for
// them, through the code the policy route sets one with. A card that
// offers none is refused, so nothing here sets a policy the turn did not
// offer. A tool that may not be set to always, or that is no longer a tool
// of theirs, is passed over.
//
// The policies are set before the turn is woken, so its next step reads
// them. Each is in the audit log as the person's own, under this call's
// request id, as the policy route's own call would be.
func (r *Runner) decideAlways(w http.ResponseWriter, req *http.Request, c api.Call) {
	t, err := getTurn(req.Context(), c.Store, req.PathValue("id"), req.PathValue("turn"))
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	a, err := getApproval(req.Context(), c.Store, t.ID, req.PathValue("approval"))
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	switch {
	case ended(t):
		api.Error(w, req, http.StatusConflict, "turn_ended", "the turn has ended, so its calls can no longer be approved or declined")
		return
	case a.Status != ApprovalPending:
		api.Error(w, req, http.StatusConflict, "answered", "this call was already "+a.Status)
		return
	case a.alwaysTools == "":
		api.Error(w, req, http.StatusConflict, "not_for_always", "this card can be approved or declined, and not answered for good")
		return
	}
	got, settled, err := settleApproval(c.Store, t.ID, a.ID, ApprovalApproved, api.ActorPerson, c.RequestID)
	switch {
	case err != nil && !errors.Is(err, errNoTurn):
		r.answer(w, req, c, err)
		return
	case !settled:
		api.Error(w, req, http.StatusConflict, "answered", "this call was answered a moment ago")
		return
	}
	// The call is approved and runs whatever comes of the policies. One that
	// cannot be set leaves that tool asking, as it did.
	ctx := context.WithoutCancel(req.Context())
	for _, name := range strings.Fields(a.alwaysTools) {
		if !r.known(ctx, c.Store, name) {
			continue
		}
		outcome, status, note := audit.OutcomeOK, http.StatusOK, "set to always by the answer Always on the card of "+a.Tool
		if err := r.storePolicy(ctx, c.Store, name, approval.Always); err != nil {
			var no *policyRefused
			if errors.As(err, &no) {
				continue
			}
			r.logf("turns: %s turn %s: setting %s to always from the card of %s: %v", c.RequestID, t.ID, name, a.Tool, err)
			outcome, status, note = audit.OutcomeError, http.StatusInternalServerError, "could not be set to always from the card of "+a.Tool
		}
		if _, err := audit.Append(ctx, c.Store, audit.Entry{
			Kind: audit.KindAPI, RequestID: c.RequestID, Actor: api.ActorPerson,
			Action: "PUT " + api.Prefix + "tools/" + name + "/policy", Outcome: outcome, Status: status, Received: note,
		}); err != nil {
			r.logf("turns: %s turn %s: recording that %s was set to always: %v", c.RequestID, t.ID, name, err)
		}
	}
	r.wake(c.Store.TenantID() + "/" + t.ID)
	api.WriteJSON(w, http.StatusOK, got)
}
