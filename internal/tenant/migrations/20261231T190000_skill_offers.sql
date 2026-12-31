-- P26-03 (decision 1128): jobs the person asked for more than once, and the
-- skill written from them that waits for their yes. There is a row for each
-- of their turns that was looked at, so none is looked at twice: none found
-- nothing in it. asked holds the times it was asked as JSON, each with its
-- chat, its turn and the person's words. The rows go with their chat.
CREATE TABLE skill_offers (
    seq          INTEGER PRIMARY KEY AUTOINCREMENT,
    id           TEXT NOT NULL UNIQUE,
    chat_id      TEXT NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
    turn_id      TEXT NOT NULL UNIQUE,
    state        TEXT NOT NULL CHECK (state IN ('none', 'offered', 'saved', 'declined')),
    asked        TEXT NOT NULL DEFAULT '[]',
    name         TEXT NOT NULL DEFAULT '',
    when_used    TEXT NOT NULL DEFAULT '',
    instructions TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL,
    answered_at  TEXT NOT NULL DEFAULT ''
) STRICT;

CREATE INDEX skill_offers_by_chat ON skill_offers(chat_id, seq);
