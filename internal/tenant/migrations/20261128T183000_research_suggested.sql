-- Research suggested before the reply (P8-07). See
-- docs/architecture/research-mode.md, "Suggested before the reply".

-- The verdict's kind question: what the person's message asks for (answer,
-- search or research) and the probability of that answer, empty and zero
-- when it was not asked. research_offer says how research was offered on
-- the turn: card, in place of the reply, or action, "Research this instead"
-- below it. research_id is the task made for the card, and research_answer
-- the person's answer on it: started, edited (started with the parts
-- changed) or answered (an ordinary reply instead). Kept with the verdict so
-- suggestions are measured like the router's other answers.
ALTER TABLE router_verdicts ADD COLUMN kind TEXT NOT NULL DEFAULT '';
ALTER TABLE router_verdicts ADD COLUMN kind_probability REAL NOT NULL DEFAULT 0;
ALTER TABLE router_verdicts ADD COLUMN research_offer TEXT NOT NULL DEFAULT '' CHECK (research_offer IN ('', 'card', 'action'));
ALTER TABLE router_verdicts ADD COLUMN research_id TEXT NOT NULL DEFAULT '';
ALTER TABLE router_verdicts ADD COLUMN research_answer TEXT NOT NULL DEFAULT '' CHECK (research_answer IN ('', 'started', 'edited', 'answered'));

-- A research task made for the card. card is empty for a task the Research
-- switch started; waiting while the card waits for the person's answer (its
-- plan runs first, and once it is read the task waits, and counts as open
-- no more); then started, edited or answered. A task answered ends as
-- stopped, with no note. card_offer is how it was offered, card_turn_id the
-- turn it was offered on, verdict_id that turn's verdict, and
-- card_probability the verdict's probability for research.
ALTER TABLE research ADD COLUMN card TEXT NOT NULL DEFAULT '' CHECK (card IN ('', 'waiting', 'started', 'edited', 'answered'));
ALTER TABLE research ADD COLUMN card_offer TEXT NOT NULL DEFAULT '' CHECK (card_offer IN ('', 'card', 'action'));
ALTER TABLE research ADD COLUMN card_turn_id TEXT NOT NULL DEFAULT '';
ALTER TABLE research ADD COLUMN verdict_id TEXT NOT NULL DEFAULT '';
ALTER TABLE research ADD COLUMN card_probability REAL NOT NULL DEFAULT 0;
