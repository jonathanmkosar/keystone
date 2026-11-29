-- Research proposed in the middle of a reply (P8-08). See
-- docs/architecture/research-mode.md, "Proposed in the middle of a reply".
-- internal/research owns this table; the turn runner reads it to know a
-- retry of a proposed card's message.

-- One row for each card the agent's propose_research call made. research_id
-- is the task made for the card (card_offer card, no verdict), chat_id the
-- chat it was proposed in, turn_id the turn whose reply is the card's
-- message, call_id the propose_research call, and reason why the agent
-- proposed it, in its own words, which the card shows. The same call is
-- given the same card. A row goes with its task, which goes with its chat.
CREATE TABLE research_proposals (
    research_id  TEXT PRIMARY KEY REFERENCES research(id) ON DELETE CASCADE,
    chat_id      TEXT NOT NULL,
    turn_id      TEXT NOT NULL,
    call_id      TEXT NOT NULL,
    reason       TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL,
    UNIQUE (turn_id, call_id)
) STRICT;

CREATE INDEX research_proposals_chat ON research_proposals (chat_id);
