-- P27-01 (decision 1122): what went wrong, and what was done about it. key
-- names the thing, so one that happens again raises times. how says what
-- noticed it, note is the person's own words about it, and what is a line
-- for them. state is new until it is looked at; then looked (nothing to say
-- yes to), proposed (waits for their yes), fixed or declined. cause is where
-- the fault was. fix is the change and check what it must make true, as JSON.
-- The rows go with their chat, and a case with its fix.
CREATE TABLE fixes (
    seq         INTEGER PRIMARY KEY AUTOINCREMENT,
    id          TEXT NOT NULL UNIQUE,
    key         TEXT NOT NULL UNIQUE,
    how         TEXT NOT NULL CHECK (how IN ('wrong', 'undone', 'declined', 'loop', 'tool', 'case')),
    chat_id     TEXT NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
    turn_id     TEXT NOT NULL,
    tool        TEXT NOT NULL DEFAULT '',
    input       TEXT NOT NULL DEFAULT '',
    what        TEXT NOT NULL,
    note        TEXT NOT NULL DEFAULT '',
    times       INTEGER NOT NULL DEFAULT 1,
    state       TEXT NOT NULL DEFAULT 'new' CHECK (state IN ('new', 'looked', 'proposed', 'fixed', 'declined')),
    cause       TEXT NOT NULL DEFAULT '' CHECK (cause IN ('', 'memory', 'outside', 'skill', 'setting', 'bug', 'none')),
    says        TEXT NOT NULL DEFAULT '',
    fix         TEXT NOT NULL DEFAULT '{}',
    tries       INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT NOT NULL,
    last_at     TEXT NOT NULL,
    answered_at TEXT NOT NULL DEFAULT ''
) STRICT;

CREATE INDEX fixes_by_chat ON fixes(chat_id, seq);

-- A case is a saved situation with what must happen in it. ran_with names
-- the words it last ran with, so a skill that changed since is seen.
CREATE TABLE fix_cases (
    seq        INTEGER PRIMARY KEY AUTOINCREMENT,
    id         TEXT NOT NULL UNIQUE,
    fix_id     TEXT NOT NULL REFERENCES fixes(id) ON DELETE CASCADE,
    skill      TEXT NOT NULL,
    said       TEXT NOT NULL,
    must       TEXT NOT NULL,
    ran_with   TEXT NOT NULL DEFAULT '',
    ok         INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    ran_at     TEXT NOT NULL DEFAULT ''
) STRICT;
