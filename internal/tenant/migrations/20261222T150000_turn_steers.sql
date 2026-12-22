-- Phase 24, steering (decision 1095): a message the person sent while a
-- turn was working. It waits here until it joins the turn at its next step,
-- becomes the turn after it, or is put in the chat unanswered because the
-- person stopped the turn.
--
-- how is join, after or stop. status is waiting, joined (it is a message of
-- turn_id), sent (it is the message of next_turn_id), left (it is in the
-- chat with no reply) or removed (the person took it back). body is the
-- message as it was sent, and message_id the message it became.
CREATE TABLE turn_steers (
    seq          INTEGER PRIMARY KEY AUTOINCREMENT,
    id           TEXT NOT NULL UNIQUE,
    turn_id      TEXT NOT NULL REFERENCES turns(id) ON DELETE CASCADE,
    chat_id      TEXT NOT NULL,
    how          TEXT NOT NULL CHECK (how IN ('join', 'after', 'stop')),
    status       TEXT NOT NULL CHECK (status IN ('waiting', 'joined', 'sent', 'left', 'removed')),
    body         TEXT NOT NULL,
    request_id   TEXT NOT NULL,
    message_id   INTEGER NOT NULL DEFAULT 0,
    next_turn_id TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL
) STRICT;

CREATE INDEX turn_steers_by_turn ON turn_steers(turn_id, status, seq);
CREATE INDEX turn_steers_by_chat ON turn_steers(chat_id, status, seq);
