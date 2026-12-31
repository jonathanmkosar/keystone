-- What a copy of a memory brought in (P28-01): each source of facts, so the
-- Memory screen lists them and the person can correct and forget them, as it
-- does for what the memory pass kept (memory_passes). There is no chat and
-- no turn behind one. copy_id is what the copy calls it: one the person
-- forgot or corrected here keeps its row, with no source when it is
-- forgotten, so an older copy does not bring it back.
CREATE TABLE memory_brought (
    copy_id    TEXT PRIMARY KEY,
    source_id  TEXT NOT NULL DEFAULT '',
    space      TEXT NOT NULL,
    sensitive  INTEGER NOT NULL DEFAULT 0 CHECK (sensitive IN (0, 1)),
    facts      TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL
) STRICT, WITHOUT ROWID;
