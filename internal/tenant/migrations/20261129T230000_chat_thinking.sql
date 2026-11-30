-- Thinking levels (P10-17): how hard a chat's model is asked to think, as
-- the person chose it. See docs/architecture/turns.md, "Thinking levels".
-- internal/turn owns this table.

-- The chat's choice, when it has one: off, low, medium, high, xhigh or max.
-- A chat with no row is on auto: the router's effort on Auto, and on a
-- picked model the call as it was before levels existed. chat_id refers to
-- this tenant's own chats, and the row goes with the chat.
CREATE TABLE chat_thinking (
    chat_id   TEXT PRIMARY KEY REFERENCES chats(id) ON DELETE CASCADE,
    level     TEXT NOT NULL,
    chosen_at TEXT NOT NULL
) STRICT, WITHOUT ROWID;
