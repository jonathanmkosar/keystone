-- One answer on a card covers the task (P10-30, decision 1050). A card may
-- be answered "For this task": the call runs, and the person's answer is a
-- leave for the tools the card names, as an answer to allow_task is
-- (P10-23).
--
-- leave_tools are the tools such an answer would cover, their names with
-- one space between, and leave_words the sentence the card says it with.
-- Both are set when the card is asked, and '' on a card with no such
-- answer.
ALTER TABLE tool_approvals ADD COLUMN leave_tools TEXT NOT NULL DEFAULT '';
ALTER TABLE tool_approvals ADD COLUMN leave_words TEXT NOT NULL DEFAULT '';
