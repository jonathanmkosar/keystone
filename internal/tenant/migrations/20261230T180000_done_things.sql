-- P23-02 (decision 1120): what an agent did that changed something, each
-- with how to undo it. did is what was done, for the person. kind names the
-- way back and data is what the tool's own code kept for it; an empty kind
-- cannot be undone, and says is then why. state is can, cannot or undone.
-- tells says undoing it reaches other people. times is above 1 only for a tool that says nothing of what it did, a
-- connector's: one reply's calls of it are one row. The rows go with their
-- chat.
CREATE TABLE done_things (
    seq        INTEGER PRIMARY KEY AUTOINCREMENT,
    id         TEXT NOT NULL UNIQUE,
    chat_id    TEXT NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
    turn_id    TEXT NOT NULL,
    call_id    TEXT NOT NULL,
    tool       TEXT NOT NULL,
    did        TEXT NOT NULL,
    times      INTEGER NOT NULL DEFAULT 1,
    state      TEXT NOT NULL CHECK (state IN ('can', 'cannot', 'undone')),
    kind       TEXT NOT NULL DEFAULT '',
    data       TEXT NOT NULL DEFAULT '{}',
    says       TEXT NOT NULL DEFAULT '',
    tells      INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    undone_at  TEXT NOT NULL DEFAULT ''
) STRICT;

CREATE INDEX done_things_by_chat ON done_things(chat_id, seq);
