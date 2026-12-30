-- The brief with mail in it (P22-13), and what was left out or turned down
-- (P22-14). SQLite cannot change a CHECK, so two tables are made again.
ALTER TABLE briefs ADD COLUMN by_model INTEGER NOT NULL DEFAULT 0; -- a model put it in order

CREATE TABLE brief_items_new (
    day     TEXT NOT NULL REFERENCES briefs(day) ON DELETE CASCADE,
    place   INTEGER NOT NULL,
    kind    TEXT NOT NULL CHECK (kind IN ('today', 'overdue', 'due', 'news', 'ask', 'tomorrow', 'note', 'problem')),
    ref     TEXT NOT NULL,                 -- the row, event, signal or problem it is about
    at      TEXT NOT NULL DEFAULT '',      -- an event's time of day, or the day something is due
    line    TEXT NOT NULL,
    detail  TEXT NOT NULL DEFAULT '',
    left_out INTEGER NOT NULL DEFAULT 0,   -- there was no room, or a model left it out
    tap     TEXT NOT NULL DEFAULT '' CHECK (tap IN ('', 'done', 'dismissed', 'stopped')),
    stopped TEXT NOT NULL DEFAULT '',      -- what a press on "not again" stopped: kind/ref
    PRIMARY KEY (day, kind, ref)
) STRICT, WITHOUT ROWID;
INSERT INTO brief_items_new(day, place, kind, ref, at, line, detail, tap) SELECT day, place, kind, ref, at, line, detail, tap FROM brief_items;
DROP TABLE brief_items;
ALTER TABLE brief_items_new RENAME TO brief_items;

CREATE TABLE brief_stopped_new (
    kind       TEXT NOT NULL CHECK (kind IN ('event', 'state', 'thread', 'sender', 'kind')),
    ref        TEXT NOT NULL,
    line       TEXT NOT NULL,
    stopped_at TEXT NOT NULL,
    by_itself  INTEGER NOT NULL DEFAULT 0, -- Keystone did it, after enough dismissals
    told       TEXT NOT NULL DEFAULT '',   -- the day whose brief said so
    PRIMARY KEY (kind, ref)
) STRICT, WITHOUT ROWID;
INSERT INTO brief_stopped_new(kind, ref, line, stopped_at) SELECT kind, ref, line, stopped_at FROM brief_stopped;
DROP TABLE brief_stopped;
ALTER TABLE brief_stopped_new RENAME TO brief_stopped;

ALTER TABLE signals ADD COLUMN told TEXT NOT NULL DEFAULT '';    -- the day whose brief had it
ALTER TABLE signals ADD COLUMN noticed TEXT NOT NULL DEFAULT ''; -- the day a notice went out for it

-- Senders the person said belong in the brief: no rule files them.
CREATE TABLE signal_wanted (
    sender   TEXT PRIMARY KEY,
    added_at TEXT NOT NULL
) STRICT, WITHOUT ROWID;
