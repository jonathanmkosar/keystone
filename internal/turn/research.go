package turn

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"github.com/jonathanmkosar/keystone/internal/router"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// Research suggested before the reply (P8-07). On Auto the router's verdict
// is asked one more question about the person's message, its kind (answer,
// search or research), on the same decision call. What the turn does with
// the answer:
//
//   - research, at or over research.suggest_confidence: the research runner
//     makes a task for the card, whose plan runs at once in its own chat; the
//     turn writes the card's message, Keystone's words, as its reply, and
//     ends with no model call. Nothing more of the research starts without
//     the person's answer on the card.
//   - research, under the level: the turn answers as it always has, and its
//     reply carries "Research this instead", which opens the card.
//
// The verdict's row keeps the kind and its probability for every message it
// was asked of, how research was offered (card or action), the task, and the
// person's answer. The research runner gives itself to the turn runner when
// it is bound (SetResearchOffers), since this package cannot import it.
//
// docs/architecture/research-mode.md, "Suggested before the reply", is the
// contract.

// The person's settings this file reads, in settings/agents.json.
const (
	// KeyResearchSuggest switches suggestions on (tenant).
	KeyResearchSuggest = "research.suggest"
	// KeyResearchSuggestConfidence is the probability at or over which a
	// message sorted as research shows the card before any reply (install).
	KeyResearchSuggestConfidence = "research.suggest_confidence"
)

// How research was offered on a turn, in router_verdicts.research_offer.
const (
	// OfferCard: the card in place of the reply.
	OfferCard = "card"
	// OfferAction: "Research this instead" below the reply.
	OfferAction = "action"
)

// The person's answer on the card, in router_verdicts.research_answer.
const (
	AnswerStarted  = "started"  // Start research, with the plan as made
	AnswerEdited   = "edited"   // Edit plan, then start
	AnswerAnswered = "answered" // Just answer
)

// CardText is the card's message, the reply a turn writes when it shows the
// card. A screen that draws the card draws it in its place; anything else
// reads these words, and so does a later model call on this branch.
const CardText = "This looks like a question for research: a report from many sources, written in the background within its own budget. " +
	"Keystone is making a plan first, and starts nothing more until you answer: Start research, Just answer, or Edit plan."

// ResearchOffer is the card a turn asks the research runner to make.
type ResearchOffer struct {
	ChatID    string
	TurnID    string
	VerdictID string
	// RequestID is the turn's request id, the call that started the card,
	// and Actor who the turn runs for.
	RequestID string
	Actor     string
	// Question is the person's message, as research would take it.
	Question string
	// Probability is the verdict's for research.
	Probability float64
}

// ResearchOffers is the research runner as the turn sees it.
type ResearchOffers interface {
	// MayOffer reports whether research may be offered for a turn of the
	// chat sent under requestID: not in a research task's own chat, and not
	// for an unattended run's turn.
	MayOffer(ctx context.Context, s *tenant.Store, chatID, requestID string) bool
	// Offer makes a research task for the card: its plan starts at once and
	// nothing more starts without the person's answer. It returns the task's
	// id. An error means no card, and the turn answers.
	Offer(ctx context.Context, s *tenant.Store, o ResearchOffer) (string, error)
}

// SetResearchOffers gives the runner the research runner. The first one
// given stays.
func (r *Runner) SetResearchOffers(o ResearchOffers) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.offers == nil {
		r.offers = o
	}
}

func (r *Runner) researchOffers() ResearchOffers {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.offers
}

// researchKinds are the kinds the verdict is asked to sort a turn's message
// among, or none: suggestions are on, the research runner is there, and the
// turn is the person's own message, not a retry, a stronger model or an
// unattended run's turn, in a chat that is not a research task's own.
func (r *Runner) researchKinds(ctx context.Context, s *tenant.Store, t row) []string {
	offers := r.researchOffers()
	if offers == nil || t.input.RetryOf != 0 || t.strongerOf != "" {
		return nil
	}
	if r.setting(ctx, s, KeyResearchSuggest) != "true" || !offers.MayOffer(ctx, s, t.ChatID, t.requestID) {
		return nil
	}
	if r.hasReport(ctx, s, t.ChatID) { // P8-09: a follow-up on the chat's report may extend it (followups.go)
		return router.KindsAfterReport
	}
	return router.Kinds
}

// offerResearch shows the card in place of the reply when the turn's
// verdict sorted the message as research with enough confidence, and says
// so: the turn then ends. Under the level, or when no card can be made, the
// verdict is marked to carry "Research this instead" and the turn answers.
func (r *Runner) offerResearch(ctx context.Context, s *tenant.Store, t *row, tail int64, say func(string, any)) (bool, *TurnError) {
	tr := t.route
	if tr != nil && tr.rec.Kind == router.KindExtend { // P8-09: the card that extends the chat's report (followups.go)
		return r.offerExtend(ctx, s, t, tail, say)
	}
	if tr == nil || !tr.routed || tr.VerdictID == "" || tr.rec.Kind != router.KindResearch {
		return false, nil
	}
	offers := r.researchOffers()
	if offers == nil {
		return false, nil
	}
	mark := func(offer, researchID string) {
		if _, err := s.DB().Exec("UPDATE router_verdicts SET research_offer = ?, research_id = ? WHERE id = ?", offer, researchID, tr.VerdictID); err != nil {
			r.logf("turns: %s turn %s: keeping how research was offered: %v", t.requestID, t.ID, err)
		}
	}
	level, err := strconv.ParseFloat(r.setting(ctx, s, KeyResearchSuggestConfidence), 64)
	if err != nil {
		r.logf("turns: %s turn %s: %s does not read, so research is offered below the reply: %v", t.requestID, t.ID, KeyResearchSuggestConfidence, err)
		level = 2 // never reached: the action, never the card
	}
	if tr.rec.KindProbability < level {
		mark(OfferAction, "")
		return false, nil
	}
	id, err := offers.Offer(ctx, s, ResearchOffer{ChatID: t.ChatID, TurnID: t.ID, VerdictID: tr.VerdictID, RequestID: t.requestID,
		Actor: t.actor, Question: newestText(s, *t), Probability: tr.rec.KindProbability})
	if err != nil {
		// Too many tasks under way, or anything else: the turn answers, and
		// the reply carries the action, which says why when it is tried.
		r.logf("turns: %s turn %s: no card for research, so the turn answers: %v", t.requestID, t.ID, err)
		mark(OfferAction, "")
		return false, nil
	}
	mark(OfferCard, id)
	msg, err := r.store(s, *t, tail, seam.RoleAssistant, []seam.Block{{Type: seam.BlockText, Text: CardText}}, meta{stopReason: string(seam.StopEnd)})
	if err != nil {
		r.logf("turns: %s turn %s: writing the card's message: %v", t.requestID, t.ID, err)
		return true, &TurnError{Code: CodeFailed, Message: "The turn failed inside Keystone. The reason is in the server's log."}
	}
	if _, err := s.DB().Exec("UPDATE turns SET stop_reason = ? WHERE id = ?", string(seam.StopEnd), t.ID); err != nil {
		r.logf("turns: %s turn %s: noting the card's end: %v", t.requestID, t.ID, err)
	}
	say(EventMessage, msg)
	return true, nil
}

// ResearchOffered is research offered on one turn of a chat, as its verdict
// keeps it.
type ResearchOffered struct {
	TurnID    string `json:"turn_id"`
	VerdictID string `json:"verdict_id"`
	// Offer is card, shown in place of the reply, or action, "Research this
	// instead" below it.
	Offer string `json:"offer"`
	// Probability is the verdict's for research.
	Probability float64 `json:"probability"`
	// ResearchID is the task made for the card, once there is one.
	ResearchID string `json:"research_id,omitempty"`
	// Answer is the person's: started, edited or answered. Empty while the
	// card waits, or before it was opened.
	Answer string `json:"answer,omitempty"`
	// UserMessageID is the person's message, and ReplyMessageID the turn's
	// reply: the card's message, or the reply that carries the action.
	UserMessageID  int64 `json:"user_message_id"`
	ReplyMessageID int64 `json:"reply_message_id"`
	// Kind is what the verdict sorted the message as: research, or extend
	// for a follow-up whose card extends the chat's report (P8-09). Filled by
	// the research routes.
	Kind string `json:"kind,omitempty"`
	// Proposed says the agent proposed the research in the middle of its
	// reply, with propose_research (P8-08, proposeresearch.go): the card
	// stands in place of the card's message, after the reply's steps and
	// words. Offer is then card, and VerdictID and Probability are empty.
	Proposed bool `json:"proposed,omitempty"`
}

const offeredColumns = `v.turn_id, v.id, v.research_offer, v.kind_probability, v.research_id, v.research_answer, t.user_message_id, t.reply_message_id`

func scanOffered(sc interface{ Scan(...any) error }) (ResearchOffered, error) {
	var o ResearchOffered
	err := sc.Scan(&o.TurnID, &o.VerdictID, &o.Offer, &o.Probability, &o.ResearchID, &o.Answer, &o.UserMessageID, &o.ReplyMessageID)
	return o, err
}

// ResearchOffersOf returns research offered in a chat, oldest first.
func ResearchOffersOf(ctx context.Context, s *tenant.Store, chatID string) ([]ResearchOffered, error) {
	rows, err := s.DB().QueryContext(ctx, "SELECT "+offeredColumns+` FROM router_verdicts v JOIN turns t ON t.id = v.turn_id
		WHERE t.chat_id = ? AND v.research_offer <> '' ORDER BY v.created_at, v.rowid`, chatID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ResearchOffered{}
	for rows.Next() {
		o, err := scanOffered(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// ResearchOfferAt returns research offered on one turn of a chat. ErrNoTurn
// when the turn is not the chat's, or offered none.
func ResearchOfferAt(ctx context.Context, s *tenant.Store, chatID, turnID string) (ResearchOffered, error) {
	o, err := scanOffered(s.DB().QueryRowContext(ctx, "SELECT "+offeredColumns+` FROM router_verdicts v JOIN turns t ON t.id = v.turn_id
		WHERE t.chat_id = ? AND t.id = ? AND v.research_offer <> '' ORDER BY v.created_at DESC, v.rowid DESC LIMIT 1`, chatID, turnID))
	if errors.Is(err, sql.ErrNoRows) {
		return ResearchOffered{}, ErrNoTurn
	}
	return o, err
}

// SetResearchOffered notes the task made for research offered on a verdict:
// the card a "Research this instead" opened.
func SetResearchOffered(ctx context.Context, s *tenant.Store, verdictID, researchID string) error {
	_, err := s.DB().ExecContext(ctx, "UPDATE router_verdicts SET research_id = ? WHERE id = ? AND research_offer <> ''", researchID, verdictID)
	return err
}

// SetResearchAnswer keeps the person's answer on the card with its verdict,
// so suggestions can be measured like the router's other answers. A card
// with no verdict (none yet: P8-08's) changes nothing.
func SetResearchAnswer(ctx context.Context, s *tenant.Store, verdictID, answer string) error {
	if verdictID == "" {
		return nil
	}
	_, err := s.DB().ExecContext(ctx, "UPDATE router_verdicts SET research_answer = ? WHERE id = ?", answer, verdictID)
	return err
}
