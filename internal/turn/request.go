package turn

import (
	"context"
	"encoding/json"

	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tools"
	"keystone/internal/tools/approval"
	"keystone/internal/tools/mandate"
)

// A request is its own approval (P23-03, decision 1121). What the person
// asked for runs with no card. The rule is approval.Decide's, with
// Call.Mandate; what code can judge of a call is internal/tools/mandate's;
// whether a call is part of the request is the review's (review.go). What is
// here is the turn's side: whether this turn works on a request at all, and
// the person's own words, addresses and the people they write to.
// docs/architecture/mandate.md is the whole of it.

// The settings of it, in settings/agents.json. Each is the person's own.
const (
	KeyMandate           = "agents.mandate"
	KeyMandateMoneyWords = "agents.mandate_money_words"
)

// MandateRequest is the value of agents.mandate under which a request
// approves what it asks for. Any other value leaves every call as it was.
const MandateRequest = "request"

// request is what one step's calls are held against.
type request struct {
	// on says a request counts as approval in this turn.
	on    bool
	words mandate.Words
	// money are the words of a tool's name that say it moves money.
	money string
}

// requestOf gathers a turn's request. A turn that works on none of the
// person's (research's, a wiki job's) has none, and its calls ask as they
// did. Anything that cannot be read names nobody.
func (r *Runner) requestOf(ctx context.Context, s *tenant.Store, t row) request {
	q := request{money: r.setting(ctx, s, KeyMandateMoneyWords)}
	if r.setting(ctx, s, KeyMandate) != MandateRequest {
		return q
	}
	said, task, ok := r.askedOf(ctx, s, t)
	if !ok {
		return q
	}
	q.on = true
	q.words.Said = append(append(r.saidInSkills(ctx, s, t), said...), task)
	if r.o.WritesTo != nil {
		own, known, err := r.o.WritesTo(ctx, s)
		if err != nil {
			r.logf("turns: %s turn %s: reading who the person writes to, so only an address they wrote names somebody: %v", t.requestID, t.ID, err)
		}
		q.words.Own, q.words.Known = own, known
	}
	return q
}

// put adds to a call of a tool that changes something what the request says
// of it.
func (q request) put(call *approval.Call, tool tools.Tool, c seam.Block) {
	if call.ReadOnly {
		return
	}
	call.Money = mandate.MovesMoney(c.Name, q.money)
	call.Mandate, call.Undo = q.on, tool.Undo
	call.Named = q.on && q.names(tool, inputOf(c.Input), call.Others)
}

// names says whether the person named everyone a call reaches. A call that
// says it reaches somebody and names nobody is one code cannot tell.
func (q request) names(tool tools.Tool, input json.RawMessage, others bool) bool {
	who, ok := mandate.Reaches(input)
	if !ok || (others && len(who) == 0) {
		return false
	}
	if tool.AsksLater {
		who = append(who, mandate.Addresses(string(input))...)
	}
	for _, w := range who {
		if !q.words.Named(w) {
			return false
		}
	}
	return true
}

// What a card and a record say of a request.
const (
	whyMoney     = "Asking because this moves money, so it asks every time."
	whyUnnamed   = "Asking because this reaches somebody you did not name."
	whyOthersNow = "Asking because this reaches other people."
	whyUnasked   = "Asking because you did not ask for this step."
	whyNoWord    = "Asking because Keystone's review did not say whether this moves money."
	ranAsked     = "Ran because you asked for it."
	ranUndoable  = "Ran because it can be undone."
	ranAlways    = "Ran under your policy for this tool: always."
)

// ranWhy is what a standing call's record says of why it ran.
func ranWhy(c approval.Call) string {
	switch {
	case !c.Mandate || (c.Policy == approval.Always && !c.Others):
		return ranAlways
	case c.Cleared:
		return ranAsked
	case c.Policy == "" && c.Undo:
		return ranUndoable
	}
	return ranAlways
}

// whyBeyond is a card's sentence in a turn where a request approves what it
// asks for: what about this call was not in it. A call of a tool the person
// set to ask, and one a tool has its own sentence for, keep theirs.
func whyBeyond(sentence, tool string, reason approval.Reason, f stepCall) string {
	switch {
	case reason == approval.ReasonOthers && f.call.Policy == approval.Ask:
		return whyOthersNow + " This tool is set to ask."
	case f.rev.state == reviewCleared && !f.rev.free && reason != approval.ReasonMoney:
		return whyNoWord
	case reason == approval.ReasonOthers && !f.call.Named:
		return whyUnnamed
	case reason == approval.ReasonOthers:
		return whyOthersNow
	case reason == approval.ReasonPolicy && f.call.Policy == "" && !f.call.ReadOnly && !asksEveryTime(tool):
		return whyUnasked
	}
	return sentence
}
