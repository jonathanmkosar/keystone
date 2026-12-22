-- Phase 26, skills and hooks (decisions 1096 and 1097).
--
-- A skill is instructions for a kind of work: a name, when it is used, and
-- how the work is done. on_ is whether the agent may load it. made_by is
-- person, or agent for one the agent wrote and the person approved on its
-- card.
CREATE TABLE skills (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL COLLATE NOCASE UNIQUE,
    used_when    TEXT NOT NULL,
    instructions TEXT NOT NULL,
    enabled      INTEGER NOT NULL DEFAULT 1,
    made_by      TEXT NOT NULL CHECK (made_by IN ('person', 'agent')),
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
) STRICT, WITHOUT ROWID;

-- The words a skill had before each change, so one can be put back.
CREATE TABLE skill_versions (
    seq          INTEGER PRIMARY KEY AUTOINCREMENT,
    skill_id     TEXT NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    used_when    TEXT NOT NULL,
    instructions TEXT NOT NULL,
    replaced_at  TEXT NOT NULL
) STRICT;

CREATE INDEX skill_versions_by_skill ON skill_versions(skill_id, seq);

-- Each time a turn loaded a skill. name and instructions are as they were.
CREATE TABLE skill_loads (
    seq          INTEGER PRIMARY KEY AUTOINCREMENT,
    skill_id     TEXT NOT NULL,
    name         TEXT NOT NULL,
    instructions TEXT NOT NULL,
    turn_id      TEXT NOT NULL REFERENCES turns(id) ON DELETE CASCADE,
    chat_id      TEXT NOT NULL,
    at           TEXT NOT NULL
) STRICT;

CREATE INDEX skill_loads_by_chat ON skill_loads(chat_id, seq);
CREATE INDEX skill_loads_by_skill ON skill_loads(skill_id, seq);

-- A hook is the person's own check around a tool call. It can stop a call
-- or add a note, and never allow one. tool is a tool's name, or a pattern
-- with * in it. words are what it looks for, one on each line, empty for
-- any call. from_time and to_time are times of day, both empty for always.
CREATE TABLE hooks (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL COLLATE NOCASE UNIQUE,
    moment     TEXT NOT NULL CHECK (moment IN ('before', 'after')),
    tool       TEXT NOT NULL,
    words      TEXT NOT NULL DEFAULT '',
    from_time  TEXT NOT NULL DEFAULT '',
    to_time    TEXT NOT NULL DEFAULT '',
    does       TEXT NOT NULL CHECK (does IN ('stop', 'note')),
    say        TEXT NOT NULL DEFAULT '',
    enabled    INTEGER NOT NULL DEFAULT 1,
    made_by    TEXT NOT NULL CHECK (made_by IN ('person', 'agent')),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    CHECK (moment = 'before' OR does = 'note')
) STRICT, WITHOUT ROWID;

-- Each time a hook stopped a call or noted one.
CREATE TABLE hook_runs (
    seq     INTEGER PRIMARY KEY AUTOINCREMENT,
    hook_id TEXT NOT NULL,
    name    TEXT NOT NULL,
    did     TEXT NOT NULL,
    tool    TEXT NOT NULL,
    turn_id TEXT NOT NULL REFERENCES turns(id) ON DELETE CASCADE,
    chat_id TEXT NOT NULL,
    call_id TEXT NOT NULL,
    at      TEXT NOT NULL
) STRICT;

CREATE INDEX hook_runs_by_hook ON hook_runs(hook_id, seq);
CREATE INDEX hook_runs_by_chat ON hook_runs(chat_id, seq);
