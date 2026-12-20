-- Keystone reviews a step before a card (P10-31, decision 1051). A tool
-- the person set to always runs after the chat read outside content when
-- Keystone's own review, made from the person's messages and the call
-- alone, found that the call follows from what they asked. And a card may
-- be answered "Always": the call runs, and the tools the card named are
-- set to always for the person.

-- sent_by says who sent a turn. 'person' is a turn a signed-in person sent
-- through the route that sends a message. '' is every other turn: one a
-- job, a schedule, a research run or a sub-agent's runner sent from code,
-- and every turn from before this column. Only a turn the person sent is
-- reviewed, and only the messages of such turns are given to the review as
-- the person's own words.
ALTER TABLE turns ADD COLUMN sent_by TEXT NOT NULL DEFAULT '';

-- review is what the review said of a call: 'cleared' on the standing row
-- of a call it let run, 'not_cleared' on the card of a call it could not
-- tie to what the person asked, 'unreviewed' on the card of a call it
-- could not judge at all, and '' on every row no review was made for.
-- review_why is the review's own short reason, a model's words, kept as
-- they were shown.
ALTER TABLE tool_approvals ADD COLUMN review TEXT NOT NULL DEFAULT '';
ALTER TABLE tool_approvals ADD COLUMN review_why TEXT NOT NULL DEFAULT '';

-- always_tools are the tools an "Always" answer on the card would set to
-- always, their names with one space between, and always_words the
-- sentence the card says it with. Both are set when the card is asked,
-- and '' on a card with no such answer.
ALTER TABLE tool_approvals ADD COLUMN always_tools TEXT NOT NULL DEFAULT '';
ALTER TABLE tool_approvals ADD COLUMN always_words TEXT NOT NULL DEFAULT '';
