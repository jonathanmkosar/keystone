-- What went wrong while Keystone worked by itself for a person (P22-08): one
-- row for each thing, counted when it happens again.
CREATE TABLE problems (
    key       TEXT PRIMARY KEY,
    what      TEXT NOT NULL,
    link      TEXT NOT NULL DEFAULT '',
    times     INTEGER NOT NULL DEFAULT 1,
    first_at  TEXT NOT NULL,
    last_at   TEXT NOT NULL,
    ended_at  TEXT NOT NULL DEFAULT ''
) STRICT, WITHOUT ROWID;
