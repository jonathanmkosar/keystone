-- The morning brief (P22-09): one a day for each person, its lines, and what
-- the person asked not to be told of again.
CREATE TABLE briefs (
    day        TEXT PRIMARY KEY,           -- YYYY-MM-DD on the person's own calendar
    written_at TEXT NOT NULL
) STRICT, WITHOUT ROWID;

CREATE TABLE brief_items (
    day    TEXT NOT NULL REFERENCES briefs(day) ON DELETE CASCADE,
    place  INTEGER NOT NULL,
    kind   TEXT NOT NULL CHECK (kind IN ('today', 'overdue', 'due', 'ask', 'tomorrow', 'problem')),
    ref    TEXT NOT NULL,                  -- the row, event or problem it is about
    at     TEXT NOT NULL DEFAULT '',       -- an event's time of day, or the day something is due
    line   TEXT NOT NULL,
    detail TEXT NOT NULL DEFAULT '',
    tap    TEXT NOT NULL DEFAULT '' CHECK (tap IN ('', 'done', 'dismissed', 'stopped')),
    PRIMARY KEY (day, kind, ref)
) STRICT, WITHOUT ROWID;

CREATE TABLE brief_stopped (
    kind       TEXT NOT NULL CHECK (kind IN ('event', 'state')),
    ref        TEXT NOT NULL,
    line       TEXT NOT NULL,
    stopped_at TEXT NOT NULL,
    PRIMARY KEY (kind, ref)
) STRICT, WITHOUT ROWID;
