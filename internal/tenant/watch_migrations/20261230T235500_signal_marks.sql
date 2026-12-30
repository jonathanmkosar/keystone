-- The check on a person's own mail (P22-12): what was first said of each
-- message, and what the person says it should have been.
ALTER TABLE signals ADD COLUMN said TEXT NOT NULL DEFAULT '' CHECK (said IN ('', 'file', 'brief', 'today'));

CREATE TABLE signal_marks (
    signal    INTEGER PRIMARY KEY REFERENCES signals(id) ON DELETE CASCADE,
    said      TEXT NOT NULL CHECK (said IN ('file', 'brief', 'today')),
    verdict   TEXT NOT NULL CHECK (verdict IN ('file', 'brief', 'today')),
    marked_at TEXT NOT NULL
) STRICT;
