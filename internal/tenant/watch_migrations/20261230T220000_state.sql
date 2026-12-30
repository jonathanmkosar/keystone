-- What a person is working toward and what was promised, by them or to them
-- (P22-07). A row is never removed: one that was dropped stays, so the same
-- promise is not raised again.
CREATE TABLE state_items (
    id         TEXT PRIMARY KEY,
    kind       TEXT NOT NULL CHECK (kind IN ('goal', 'promise')),
    words      TEXT NOT NULL CHECK (words <> ''),
    who        TEXT NOT NULL DEFAULT '',
    -- me: the person owes it. them: someone owes the person. A goal has none.
    owes       TEXT NOT NULL DEFAULT '' CHECK (owes IN ('', 'me', 'them')),
    due        TEXT NOT NULL DEFAULT '',   -- a day, YYYY-MM-DD, on the person's own calendar
    due_words  TEXT NOT NULL DEFAULT '',   -- the words the day was worked out from
    status     TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'done', 'dropped')),
    source     TEXT NOT NULL CHECK (source IN ('hand', 'chat', 'mail', 'calendar')),
    source_id  TEXT NOT NULL DEFAULT '',   -- the turn, message or event it came from
    stated     INTEGER NOT NULL DEFAULT 1 CHECK (stated IN (0, 1)),
    confirmed  INTEGER NOT NULL DEFAULT 0 CHECK (confirmed IN (0, 1)),
    sensitive  INTEGER NOT NULL DEFAULT 0 CHECK (sensitive IN (0, 1)),
    created_at TEXT NOT NULL,
    changed_at TEXT NOT NULL,
    closed_at  TEXT NOT NULL DEFAULT ''
) STRICT, WITHOUT ROWID;

CREATE INDEX state_items_open ON state_items(status, due);
