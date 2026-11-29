package research

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/turn"
)

// Research proposed in the middle of a reply (P8-08). The agent's
// propose_research call is answered by the turn runner, which asks this
// runner for a card through the hook it was given when bound (Propose is
// turn.ResearchProposer). The card is P8-07's: an ordinary task made for
// the card, offered in place of the reply (the card's message), whose plan
// runs at once and which starts nothing more without the person's answer.
// It has no verdict. research_proposals keeps what is the agent's: the
// turn, the call and the reason, which the card shows as why.
//
// The answers, the routes and the screen are P8-07's (card.go): Just
// answer sends a retry of the card's message, so the reply goes on from
// propose_research's answer as a branch beside the card.
//
// docs/architecture/research-mode.md, "Proposed in the middle of a reply",
// is the contract.

// The card's why, for research the agent proposed.
const (
	proposedWhy       = "Proposed by the agent in the middle of its reply"
	proposedWhyReason = proposedWhy + ": "
)

// Propose makes a task for the card of research the agent proposed with
// propose_research. The same call is given the same card. It is
// turn.ResearchProposer.
func (r *Runner) Propose(ctx context.Context, s *tenant.Store, p turn.ResearchProposal) (string, error) {
	var have string
	err := s.DB().QueryRowContext(ctx, "SELECT research_id FROM research_proposals WHERE turn_id = ? AND call_id = ?", p.TurnID, p.CallID).Scan(&have)
	switch {
	case err == nil:
		return have, nil
	case !errors.Is(err, sql.ErrNoRows):
		return "", err
	}
	j, err := r.Start(ctx, s, p.ChatID, p.RequestID, p.Actor, StartBody{Question: p.Question,
		card: &cardStart{offer: turn.OfferCard, turnID: p.TurnID}})
	if err != nil {
		return "", err
	}
	reason := strings.Join(strings.Fields(p.Reason), " ")
	if _, err := s.DB().ExecContext(ctx, "INSERT INTO research_proposals (research_id, chat_id, turn_id, call_id, reason, created_at) VALUES (?, ?, ?, ?, ?, ?)",
		j.ID, p.ChatID, p.TurnID, p.CallID, reason, stamp()); err != nil {
		// The card stands, with no verdict: its why is the general one, and
		// it is not listed among the chat's offers.
		r.logf("research: %s keeping why task %s was proposed: %v", p.RequestID, j.ID, err)
	}
	return j.ID, nil
}

// whyProposed is the card's why for a task the agent proposed, with the
// reason it gave, or empty for any other task.
func whyProposed(ctx context.Context, s *tenant.Store, researchID string) string {
	var reason string
	if err := s.DB().QueryRowContext(ctx, "SELECT reason FROM research_proposals WHERE research_id = ?", researchID).Scan(&reason); err != nil {
		return ""
	}
	if reason = strings.TrimSpace(reason); reason == "" {
		return proposedWhy + "."
	}
	if !strings.ContainsAny(reason[len(reason)-1:], ".!?") {
		reason += "."
	}
	return proposedWhyReason + reason
}

// proposalsOf is the research the agent proposed in a chat, oldest first,
// as offers: each in place of its turn's reply, the card's message.
func proposalsOf(ctx context.Context, s *tenant.Store, chatID string) ([]turn.ResearchOffered, error) {
	rows, err := s.DB().QueryContext(ctx, `SELECT p.turn_id, p.research_id, r.card, t.user_message_id, t.reply_message_id
		FROM research_proposals p JOIN research r ON r.id = p.research_id JOIN turns t ON t.id = p.turn_id
		WHERE p.chat_id = ? ORDER BY p.created_at, p.rowid`, chatID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []turn.ResearchOffered{}
	for rows.Next() {
		o := turn.ResearchOffered{Offer: turn.OfferCard, Proposed: true}
		var card string
		if err := rows.Scan(&o.TurnID, &o.ResearchID, &card, &o.UserMessageID, &o.ReplyMessageID); err != nil {
			return nil, err
		}
		if card != CardWaiting {
			o.Answer = card // started, edited or answered: the verdict's words
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
