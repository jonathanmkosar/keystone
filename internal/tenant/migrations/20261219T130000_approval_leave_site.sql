-- One answer covers a site for the task (P10-29, decision 1048). A card for
-- a plain click or typing on a signed-in site may be answered "Yes, and for
-- this task": the call runs, and the person's answer is a leave for that
-- site, as an answer to allow_task is (P10-23).
--
-- leave_site is the site such an answer would cover: set when the card is
-- asked, for a call a leave could cover, and '' on every other card.
ALTER TABLE tool_approvals ADD COLUMN leave_site TEXT NOT NULL DEFAULT '';
