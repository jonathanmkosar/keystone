package turn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/internal/tools"
)

// Research proposed in the middle of a reply (P8-08). The agent finds, a
// few searches in, that a question needs many more sources, and calls
// propose_research with the question and why. The call always asks,
// whatever the person's policy for the tool, and its asking is P8-07's
// research card, not an approval card:
//
//   - approveStep gives approval.Decide the call with the policy ask
//     (never stays never), so Decide says ask, and the call is planned as a
//     proposal rather than written as an approval;
//   - once the step's other calls are answered, the research runner makes
//     a card for it through the hook P8-07 gave (ResearchProposer, found
//     on the hook), whose plan is made at once and which starts nothing
//     more without the person's answer;
//   - the call is answered with Keystone's words, recorded in the audit
//     log as not run, and the turn writes the card's message as its reply
//     and ends: the model is not called again. The person's answer on the
//     card is what happens next: Start research, Edit plan, or Just
//     answer, which is a retry of the card's message, so the reply goes on
//     from the tool's answer, as a branch beside the card.
//
// The registry never runs the tool: no approval is made for it, so
// tools.Run would refuse it. It is offered only where someone can answer
// the card (not in a research task's own chat, not in an unattended run),
// and the standing instructions say when to use it
// (agents.propose_research_text, beside agents.ask_when_unsure_text).
//
// docs/architecture/research-mode.md, "Proposed in the middle of a reply",
// is the contract.

// ProposeResearchTool is the tool's name.
const ProposeResearchTool = "propose_research"

// KeyProposeResearch is the paragraph added to the standing instructions of
// a call that offers propose_research: when to propose research.
const KeyProposeResearch = "agents.propose_research_text"

// ProposedCardText is the card's message, the reply a turn writes when the
// agent proposed research. A screen that draws the card draws it in its
// place, after the reply's steps; anything else reads these words, and so
// does a later model call on this branch.
const ProposedCardText = "Research proposed: this question needs more sources than a few searches give. " +
	"Keystone is making a plan first, and starts nothing more until you answer: Start research, Just answer, or Edit plan."

// What the model reads in place of propose_research's result. None of them
// says the tool ran: the card asks, and research starts only on the
// person's answer.
const (
	textProposed = "Not run by itself: research on this question is proposed to the person on a card in the chat, with its plan, its budget and about how long it takes, and your reply ends here. " +
		"Research starts only if they choose Start research. If they choose Just answer, answer from what you already have, and do not propose research again."
	textProposedTwice = "Research was already proposed in this reply, so this call made no second card."
	textJustAnswer    = "The person chose Just answer on the research card, so research is not proposed again in this reply. Answer from what you already have."
	textNotHere       = "Research cannot be proposed here: no one can answer its card in this chat (a research task's own chat, or work that runs by itself). Answer from what you have."
	textNoResearch    = "Research cannot be proposed: research mode is not running on this server. Answer from what you have."
	textProposeStop   = "The turn was stopped, so research was not proposed."
	textNoCard        = "Research could not be proposed: %s. Answer from what you have, and say so if more sources would help."
)

// ResearchProposal is the card a turn asks the research runner to make for
// a propose_research call.
type ResearchProposal struct {
	ChatID string
	TurnID string
	// CallID is the propose_research call. The same call is given the same
	// card, so a step answered again after a restart makes no second one.
	CallID string
	// RequestID is the turn's request id, the call that started the card,
	// and Actor who the turn runs for.
	RequestID string
	Actor     string
	// Question is the question as research would take it, and Reason why
	// the agent proposed research, which the card shows.
	Question string
	Reason   string
}

// ResearchProposer is the research runner as propose_research sees it. The
// runner given to SetResearchOffers is asked for it, so P8-07's hook is
// unchanged.
type ResearchProposer interface {
	// Propose makes a research task for the card: its plan starts at once
	// and nothing more starts without the person's answer. It returns the
	// task's id. An error means no card, and the model is told why.
	Propose(ctx context.Context, s *tenant.Store, p ResearchProposal) (string, error)
}

// AddProposeResearchTool adds propose_research to a registry.
func AddProposeResearchTool(reg *tools.Registry) error {
	return reg.Add(ProposeResearch())
}

// proposeArgs is propose_research's input.
type proposeArgs struct {
	Question string `json:"question"`
	Reason   string `json:"reason"`
}

func readProposal(raw json.RawMessage) proposeArgs {
	var a proposeArgs
	_ = json.Unmarshal(raw, &a) // what does not read is empty
	a.Question, a.Reason = strings.Join(strings.Fields(a.Question), " "), strings.Join(strings.Fields(a.Reason), " ")
	return a
}

// ProposeResearch is the propose_research tool, for a registry put together
// by hand (a test's).
func ProposeResearch() tools.Tool {
	return tools.Tool{
		Name: ProposeResearchTool,
		Description: "Propose research on the person's question: a cited report from many sources, written in the background within its own budget. " +
			"Use it when a few searches have not answered the question and a good answer needs many more sources. " +
			"The person is shown a card with the plan, the budget and about how long it takes, and your reply ends there: research starts only if they choose it, and if they choose Just answer you answer from what you have. " +
			"Write the question so it stands alone, and say in one sentence why research would help.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{` +
			`"question":{"type":"string","description":"The question as research would take it, standing alone."},` +
			`"reason":{"type":"string","description":"Why research would help, in one sentence the person reads on the card."}},"required":["question","reason"]}`),
		// It changes something: what it leads to starts work that spends
		// money without the person watching. It always asks, and its asking
		// is the research card (approveStep), so no approval is ever made
		// for it and the registry never runs it. Its answer is Keystone's
		// own words.
		Inside: true,
		Describe: func(input json.RawMessage) string {
			if q := readProposal(input).Question; q != "" {
				return fmt.Sprintf("Propose research on “%s”, on a card that asks before anything starts.", q)
			}
			return "Propose research, on a card that asks before anything starts."
		},
		Run: func(context.Context, tools.Input) (string, error) {
			return "", errors.New("propose_research is answered by the research card in the chat, and never runs by itself")
		},
	}
}

// offersTool says whether a call's tools hold the named one.
func offersTool(offered []seam.Tool, name string) bool {
	for _, d := range offered {
		if d.Name == name {
			return true
		}
	}
	return false
}

// proposerFor is the research runner as a proposer, for a turn that may
// propose research, or nil and what the model reads instead: not on a
// server with no research runner, not in a research task's own chat or an
// unattended run's turn, and not in the turn that answers a proposed card
// with Just answer.
func (r *Runner) proposerFor(ctx context.Context, s *tenant.Store, t row) (ResearchProposer, string) {
	offers := r.researchOffers()
	p, ok := offers.(ResearchProposer)
	switch {
	case offers == nil || !ok:
		return nil, textNoResearch
	case !offers.MayOffer(ctx, s, t.ChatID, t.requestID):
		return nil, textNotHere
	case r.answersProposal(s, t):
		return nil, textJustAnswer
	}
	return p, ""
}

// answersProposal says the turn is a retry of a proposed card's message:
// Just answer, or the person making the card's reply again. Such a turn
// goes on from propose_research's answer and proposes no more research.
func (r *Runner) answersProposal(s *tenant.Store, t row) bool {
	if t.input.RetryOf == 0 {
		return false
	}
	var n int
	err := s.DB().QueryRow(`SELECT count(*) FROM research_proposals p JOIN turns t ON t.id = p.turn_id
		WHERE p.chat_id = ? AND t.reply_message_id = ?`, t.ChatID, t.input.RetryOf).Scan(&n)
	if err != nil {
		r.logf("turns: %s turn %s: reading whether it answers a proposed card, so it proposes no research: %v", t.requestID, t.ID, err)
		return true
	}
	return n > 0
}

// withoutProposal leaves propose_research out of a call's tools when the
// turn may not propose research: no one could answer its card. It stays in
// a turn that answers a proposed card, whose history holds the call, and a
// call there is refused.
func (r *Runner) withoutProposal(ctx context.Context, s *tenant.Store, t row, offered []seam.Tool) []seam.Tool {
	if !offersTool(offered, ProposeResearchTool) {
		return offered
	}
	if p, why := r.proposerFor(ctx, s, t); p != nil || why == textJustAnswer {
		return offered
	}
	out := make([]seam.Tool, 0, len(offered)-1)
	for _, d := range offered {
		if d.Name != ProposeResearchTool {
			out = append(out, d)
		}
	}
	return out
}

// withProposing adds agents.propose_research_text to the standing
// instructions of a call that offers propose_research, after
// agents.ask_when_unsure_text: when to propose research. A call without the
// tool, a setting that does not read and an empty one add nothing.
func (r *Runner) withProposing(ctx context.Context, s *tenant.Store, system string, offered []seam.Tool) string {
	if !offersTool(offered, ProposeResearchTool) {
		return system
	}
	words, err := tenantsettings.Get(ctx, s, r.reg, KeyProposeResearch)
	if err != nil {
		return system
	}
	return withRule(system, strings.TrimSpace(words))
}

// proposeCall answers one propose_research call that its step decided asks:
// the research card is made, once for the call and once for the step, and
// the call is answered with Keystone's words and recorded as not run. made
// is the card's task once there is one: the step then ends with the card.
func (r *Runner) proposeCall(ctx context.Context, s *tenant.Store, t row, c tools.Call, made *string) tools.Result {
	if ctx.Err() != nil {
		return r.o.Tools.Decline(c, textProposeStop)
	}
	if *made != "" {
		return r.o.Tools.Decline(c, textProposedTwice)
	}
	p, why := r.proposerFor(ctx, s, t)
	if p == nil {
		return r.o.Tools.Decline(c, why)
	}
	args := readProposal(c.Input)
	if args.Question == "" {
		args.Question = strings.TrimSpace(newestText(s, t))
	}
	id, err := p.Propose(ctx, s, ResearchProposal{ChatID: t.ChatID, TurnID: t.ID, CallID: c.ID, RequestID: t.requestID, Actor: t.actor,
		Question: args.Question, Reason: args.Reason})
	if err != nil {
		r.logf("turns: %s turn %s: no card for the research the agent proposed: %v", t.requestID, t.ID, err)
		return r.o.Tools.Decline(c, fmt.Sprintf(textNoCard, strings.TrimSuffix(err.Error(), ".")))
	}
	*made = id
	return r.o.Tools.Decline(c, textProposed)
}

// endWithCard ends a step whose propose_research call made a card: the
// card's message is the turn's reply, and the model is not called again.
func (r *Runner) endWithCard(s *tenant.Store, t row, tail int64, say func(string, any)) (int64, bool, *TurnError, bool) {
	msg, err := r.store(s, t, tail, seam.RoleAssistant, []seam.Block{{Type: seam.BlockText, Text: ProposedCardText}}, meta{stopReason: string(seam.StopEnd)})
	if err != nil {
		r.logf("turns: %s turn %s: writing the proposed card's message: %v", t.requestID, t.ID, err)
		return tail, false, &TurnError{Code: CodeFailed, Message: "The turn failed inside Keystone. The reason is in the server's log."}, false
	}
	if _, err := s.DB().Exec("UPDATE turns SET stop_reason = ? WHERE id = ?", string(seam.StopEnd), t.ID); err != nil {
		r.logf("turns: %s turn %s: noting the proposed card's end: %v", t.requestID, t.ID, err)
	}
	say(EventMessage, msg)
	return msg.ID, false, nil, false
}
