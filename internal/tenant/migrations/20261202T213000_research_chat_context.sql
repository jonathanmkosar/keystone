-- Research keeps what was said in the chat it was started from (decision
-- 1006). A question such as "check all that on their website" names
-- nothing by itself: what "that" and "their" are is in the messages before
-- it. chat_context is the end of that chat, as text, taken once when the
-- task starts, and sent with the question to the plan, each part and the
-- report. Empty for a task started in a chat with nothing before the
-- question, and for every task made before this.
ALTER TABLE research ADD COLUMN chat_context TEXT NOT NULL DEFAULT '';
