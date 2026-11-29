package research

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/jonathanmkosar/keystone/internal/chat"
	"github.com/jonathanmkosar/keystone/internal/router"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/internal/turn"
	"github.com/jonathanmkosar/keystone/internal/unattended"
)

// The card (P8-07): every way of starting research but the Research switch
// goes through one card in the chat, which shows the question, the plan,
// the budget, about how long it will take and why it was suggested, and
// asks: Start research, Just answer, or Edit plan.
//
// A task made for the card is an ordinary research task, with card set to
// waiting. Its plan step runs at once, as any task's does, under the task's
// own request id and budget, so the person sees real parts and the plan's
// cost is recorded either way and counts against the budget if they start.
// Once the plan is read the task waits: no goroutine works it, and it does
// not count as open. An answer moves it on:
//
//   - Start research, or Edit plan with the parts changed: the task goes on
//     to its parts with that plan, as a task the switch started does.
//   - Just answer: the task ends as stopped, with no note, and when the card
//     stood in place of the reply the message is answered as an ordinary
//     turn, a branch beside the card.
//
// A card left unanswered does nothing. Nothing of research starts beyond
// its plan without an answer, which is the approval policy's rule for
// starting a task (decision 0295) applied to the card.
//
// docs/architecture/research-mode.md, "The card" and "Suggested before the
// reply", is the contract.

// The states of a card, in Card.State.
const (
	// CardWaiting: the card waits for the person's answer. Its plan may
	// still be being made; Card.Ready says it is made.
	CardWaiting = "waiting"
	// CardStarted: Start research, with the plan as it was made.
	CardStarted = "started"
	// CardEdited: Edit plan, then start, with the parts the person changed.
	CardEdited = "edited"
	// CardAnswered: Just answer. The task ended unstarted.
	CardAnswered = "answered"
)

// KeyMinutesPerPart is the install's setting for about how long one round
// of parts takes, in minutes, which the card's estimate is made from.
const KeyMinutesPerPart = "research.minutes_per_part"

// keyAtOnce is the sub-agents' setting for how many work at once.
const keyAtOnce = "agents.subagents_at_once"

// The errors of the card's answers, beside Start's.
var (
	errAnswered = errors.New("the card has its answer")
	errNotReady = errors.New("the plan is not made yet")
)

// Card is a task made for the card, as the routes show it.
type Card struct {
	// State is waiting, started, edited or answered.
	State string `json:"state"`
	// Offer is how research was offered: card, in place of the reply, or
	// action, opened from "Research this instead" below a reply.
	Offer string `json:"offer"`
	// TurnID is the turn it was offered on, and VerdictID that turn's
	// verdict, which keeps the person's answer.
	TurnID    string `json:"turn_id"`
	VerdictID string `json:"verdict_id,omitempty"`
	// Probability is the verdict's for research.
	Probability float64 `json:"probability,omitempty"`
	// Ready says the plan is made and the card waits for an answer: Start
	// research and Edit plan may be asked.
	Ready bool `json:"ready"`
	// Why says, in Keystone's words, why research was suggested.
	Why string `json:"why"`
	// Minutes is about how long the research would take from the start, by
	// the plan's parts, or by the most parts while the plan is made.
	Minutes int `json:"minutes"`
	// Extends is the report the task extends, on a card for a follow-up on a
	// report (P8-09, followups.go). Absent on a card for new research.
	Extends *CardExtends `json:"extends,omitempty"`
}

// CardStartBody is the body of POST chats/{id}/research/{research}/start.
type CardStartBody struct {
	// Plan is the parts to start with, when the person changed them (Edit
	// plan): from one to the task's most parts, each a title and what to find
	// out. Absent starts with the plan as it was made.
	Plan []PlanPart `json:"plan,omitempty"`
}

// AnswerReply answers POST chats/{id}/research/{research}/answer.
type AnswerReply struct {
	// Research is the task, ended unstarted.
	Research Research `json:"research"`
	// Turn is the ordinary turn that answers the message, when the card
	// stood in place of the reply: a branch beside the card. Absent for a
	// card opened below a reply, whose reply is there already.
	Turn *turn.Turn `json:"turn,omitempty"`
}

// CardsBody is the body of POST chats/{id}/research/cards: "Research this
// instead" below a reply.
type CardsBody struct {
	// TurnID is the turn whose reply carries the action.
	TurnID string `json:"turn_id"`
}

// cardStart is what makes a task the card's, given to Start.
type cardStart struct {
	offer, turnID, verdictID string
	probability              float64
}

// columns are the card's column values, for Start's insert: card,
// card_offer, card_turn_id, verdict_id, card_probability.
func (c *cardStart) columns() []any {
	if c == nil {
		return []any{"", "", "", "", 0.0}
	}
	return []any{CardWaiting, c.offer, c.turnID, c.verdictID, c.probability}
}

// cardHolds says a task's goroutine has nothing to do: the card waits for
// its answer with the plan made, or the person answered it instead. Neither
// writes a note.
func cardHolds(j row) bool {
	switch j.card {
	case CardAnswered:
		return true
	case CardWaiting:
		return j.Stage == StageParts && !j.stopAsked && !ended(j.stored)
	}
	return false
}

// MayOffer says research may be offered for a turn of the chat sent under
// requestID: not in a research task's own chat, and not for a turn of an
// unattended run (a sub-agent's, a background task's, a schedule's, a
// research task's). It is turn.ResearchOffers' first half.
func (r *Runner) MayOffer(ctx context.Context, s *tenant.Store, chatID, requestID string) bool {
	if isWork(ctx, s, chatID) {
		return false
	}
	_, unattendedRun, err := unattended.ForRequest(ctx, s.DB(), requestID)
	return err == nil && !unattendedRun
}

// Offer makes a task for the card shown in place of a turn's reply. It is
// turn.ResearchOffers' second half.
func (r *Runner) Offer(ctx context.Context, s *tenant.Store, o turn.ResearchOffer) (string, error) {
	j, err := r.Start(ctx, s, o.ChatID, o.RequestID, o.Actor, StartBody{Question: o.Question,
		card: &cardStart{offer: turn.OfferCard, turnID: o.TurnID, verdictID: o.VerdictID, probability: o.Probability}})
	return j.ID, err
}

// OpenCard is "Research this instead": the card for a reply research was
// offered below, made once. made says it was made by this call.
func (r *Runner) OpenCard(ctx context.Context, s *tenant.Store, chatID, startedRequest, actor string, body CardsBody) (Research, bool, error) {
	if _, err := chat.Get(s, chatID); err != nil {
		return Research{}, false, err
	}
	o, err := turn.ResearchOfferAt(ctx, s, chatID, strings.TrimSpace(body.TurnID))
	if errors.Is(err, turn.ErrNoTurn) {
		return Research{}, false, fmt.Errorf("%w: research was not offered on that turn of this chat", errInvalid)
	}
	if err != nil {
		return Research{}, false, err
	}
	have, err := list(ctx, s.DB(), "chat_id = ? AND card_turn_id = ?", chatID, o.TurnID)
	if err != nil {
		return Research{}, false, err
	}
	if len(have) > 0 {
		return r.show(ctx, s, have[len(have)-1]), false, nil
	}
	if o.Offer != turn.OfferAction {
		return Research{}, false, fmt.Errorf("%w: that turn's card is in place of its reply", errInvalid)
	}
	if kind, _ := turn.VerdictKind(ctx, s, o.VerdictID); kind == router.KindExtend { // P8-09: "Extend the report instead" (followups.go)
		return r.openExtendCard(ctx, s, chatID, startedRequest, actor, o)
	}
	asked, err := chat.GetMessage(s, chatID, o.UserMessageID)
	if err != nil {
		return Research{}, false, err
	}
	j, err := r.Start(ctx, s, chatID, startedRequest, actor, StartBody{Question: seam.Text(seam.Message{Role: asked.Role, Blocks: asked.Blocks}),
		card: &cardStart{offer: turn.OfferAction, turnID: o.TurnID, verdictID: o.VerdictID, probability: o.Probability}})
	if err != nil {
		return Research{}, false, err
	}
	if err := turn.SetResearchOffered(ctx, s, o.VerdictID, j.ID); err != nil {
		r.logf("research: keeping task %s with the verdict it was offered on: %v", j.ID, err)
	}
	return j, true, nil
}

// checkPlan is the plan the person wrote on the card, tidied: each part's
// title and task trimmed and on one line, a part with neither left out, a
// title made from the task when it has none. It refuses no parts and more
// than most.
func checkPlan(plan []PlanPart, most int) ([]PlanPart, error) {
	line := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	var out []PlanPart
	for _, p := range plan {
		p.Title, p.Task = line(p.Title), line(p.Task)
		switch {
		case p.Title == "" && p.Task == "":
			continue
		case p.Task == "":
			p.Task = p.Title
		case p.Title == "":
			words := strings.Fields(p.Task)
			if len(words) > 6 {
				words = words[:6]
			}
			p.Title = strings.TrimRight(strings.Join(words, " "), ".,;:")
		}
		out = append(out, p)
	}
	switch {
	case len(out) == 0:
		return nil, fmt.Errorf("%w: the plan has no parts: give at least one", errInvalid)
	case len(out) > most:
		return nil, fmt.Errorf("%w: the plan has %d parts, and a task takes at most %d", errInvalid, len(out), most)
	}
	return out, nil
}

func samePlan(a, b []PlanPart) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// waitingCard reads a task of a chat that was made for the card and still
// waits for its answer.
func (r *Runner) waitingCard(ctx context.Context, s *tenant.Store, chatID, id string) (row, error) {
	j, err := getInChat(ctx, s, chatID, id)
	if err != nil {
		return row{}, err
	}
	switch j.card {
	case "":
		return row{}, fmt.Errorf("%w: this research task was not made for a card", errInvalid)
	case CardWaiting:
		return j, nil
	}
	return row{}, fmt.Errorf("%w: it was answered: %s", errAnswered, j.card)
}

// StartCard is Start research, or Edit plan then start: the task goes on to
// its parts with the plan as it was made, or with the parts in body.
func (r *Runner) StartCard(ctx context.Context, s *tenant.Store, chatID, id string, body CardStartBody) (Research, error) {
	j, err := r.waitingCard(ctx, s, chatID, id)
	if err != nil {
		return Research{}, err
	}
	if ended(j.stored) {
		why := "it ended before its plan was made"
		if j.Error != nil && j.Error.Message != "" {
			why = j.Error.Message
		}
		return Research{}, fmt.Errorf("%w: the research cannot start: %s", errInvalid, why)
	}
	if j.Stage != StageParts || len(j.Plan) == 0 {
		return Research{}, fmt.Errorf("%w: wait for the plan, then start", errNotReady)
	}
	plan, state := j.Plan, CardStarted
	if body.Plan != nil {
		edited, err := checkPlan(body.Plan, j.maxParts)
		if err != nil {
			return Research{}, err
		}
		if !samePlan(edited, j.Plan) {
			plan, state = edited, CardEdited
		}
	}
	raw, err := json.Marshal(plan)
	if err != nil {
		return Research{}, err
	}
	err = inTx(ctx, s, func(tx *sql.Tx) error {
		n, err := open(ctx, tx)
		if err != nil {
			return err
		}
		if n >= r.o.Config.OpenMax {
			return fmt.Errorf("%w: %d are under way, the most one person may have", errTooMany, n)
		}
		res, err := tx.ExecContext(ctx, "UPDATE research SET card = ?, plan = ?, progress = ? WHERE id = ? AND card = 'waiting'",
			state, string(raw), "Starting "+count(len(plan), "part", "parts"), j.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("%w: it was answered a moment ago", errAnswered)
		}
		return nil
	})
	if err != nil {
		return Research{}, err
	}
	if err := turn.SetResearchAnswer(ctx, s, j.verdictID, state); err != nil {
		r.logf("research: %s keeping the answer on task %s with its verdict: %v", j.requestID, j.ID, err)
	}
	r.kick(s.TenantID(), j.ID)
	if j, err = get(ctx, s.DB(), j.ID); err != nil {
		return Research{}, err
	}
	return r.show(ctx, s, j), nil
}

// AnswerCard is Just answer: the task ends unstarted, with no note, a plan
// still being made is stopped, and when the card stood in place of the
// reply the message is answered as an ordinary turn, a retry of the card's
// message, so the answer is a branch beside the card. startedRequest and
// actor are the call's, which the turn is sent under.
func (r *Runner) AnswerCard(ctx context.Context, s *tenant.Store, chatID, id, startedRequest, actor string) (AnswerReply, error) {
	j, err := r.waitingCard(ctx, s, chatID, id)
	if err != nil {
		return AnswerReply{}, err
	}
	set, args := "card = 'answered', progress = 'Answered instead'", []any{}
	if !ended(j.stored) {
		set += ", status = 'stopped', stage = '', ended_at = ?"
		args = append(args, stamp())
	}
	res, err := s.DB().ExecContext(ctx, "UPDATE research SET "+set+" WHERE id = ? AND card = 'waiting'", append(args, j.ID)...)
	if err != nil {
		return AnswerReply{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return AnswerReply{}, fmt.Errorf("%w: it was answered a moment ago", errAnswered)
	}
	r.stopOwn(ctx, s, j) // a plan still being made
	r.wake(s.TenantID() + "/" + j.ID)
	if err := turn.SetResearchAnswer(ctx, s, j.verdictID, turn.AnswerAnswered); err != nil {
		r.logf("research: %s keeping the answer on task %s with its verdict: %v", j.requestID, j.ID, err)
	}
	if spent, err := unattended.Spent(ctx, s, j.requestID); err == nil {
		if err := change(ctx, s, j.ID, "spent_micros = ?", spent); err != nil && !errors.Is(err, errNoResearch) {
			r.logf("research: %s noting what task %s spent on its plan: %v", j.requestID, j.ID, err)
		}
	}
	var reply AnswerReply
	if j.cardOffer == turn.OfferCard && r.bound() != nil {
		offered, err := turn.Get(ctx, s, chatID, j.cardTurnID)
		if err != nil {
			return AnswerReply{}, err
		}
		if offered.ReplyMessageID != 0 {
			sent, err := r.bound().Send(ctx, s, chatID, startedRequest, actor, turn.SendBody{RetryOf: offered.ReplyMessageID}, turn.Carry{})
			if err != nil {
				return AnswerReply{}, err
			}
			reply.Turn = &sent
		}
	}
	if j, err = get(ctx, s.DB(), j.ID); err != nil {
		return AnswerReply{}, err
	}
	reply.Research = r.show(ctx, s, j)
	return reply, nil
}

// withCard fills a task's card for the routes, and says where a card's task
// is in its own words.
func (r *Runner) withCard(ctx context.Context, s *tenant.Store, j row, out *Research) {
	if j.card == "" {
		return
	}
	c := &Card{State: j.card, Offer: j.cardOffer, TurnID: j.cardTurnID, VerdictID: j.verdictID, Probability: j.cardProbability}
	c.Ready = j.card == CardWaiting && j.Stage == StageParts && !ended(j.stored)
	switch j.cardOffer {
	case turn.OfferCard:
		c.Why = fmt.Sprintf("Suggested because Auto read your message as one for research, %d%% sure.", int(math.Round(j.cardProbability*100)))
	default:
		c.Why = "Opened from “Research this instead” below the reply."
	}
	if j.cardOffer == turn.OfferCard && j.verdictID == "" {
		if why := whyProposed(ctx, s, j.ID); why != "" {
			c.Why = why // P8-08: the agent proposed it, and says why (propose.go)
		}
	}
	parts := len(j.Plan)
	if parts == 0 {
		parts = j.maxParts
	}
	c.Minutes = r.minutes(ctx, s, parts)
	switch {
	case c.Ready:
		out.Progress = "Waiting for your answer"
	case j.card == CardWaiting && !ended(j.stored):
		out.Progress = "Making the plan"
	}
	withExtendCard(j, c) // P8-09: what it extends, and why (followups.go)
	out.Card = c
}

// minutes is about how long research of so many parts takes: the parts in
// rounds of agents.subagents_at_once, and one round more for the report,
// each research.minutes_per_part. A setting that does not read counts as
// one.
func (r *Runner) minutes(ctx context.Context, s *tenant.Store, parts int) int {
	reg, err := registry()
	if err != nil {
		return 0
	}
	number := func(key string) int {
		v, err := tenantsettings.Get(ctx, s, reg, key)
		if err != nil {
			return 1
		}
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || n < 1 {
			return 1
		}
		return n
	}
	each, atOnce := number(KeyMinutesPerPart), number(keyAtOnce)
	rounds := (max(parts, 1) + atOnce - 1) / atOnce
	return (rounds + 1) * each
}
