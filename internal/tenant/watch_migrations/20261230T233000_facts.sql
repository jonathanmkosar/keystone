-- The fact ledger (P22-06): every fact Keystone learned, from when it was
-- true, and what replaced it. Nothing here is erased when a fact is
-- replaced; a fact the person asked to forget goes.
CREATE TABLE memory_facts (
    id          INTEGER PRIMARY KEY,
    words       TEXT NOT NULL,
    adapter     TEXT NOT NULL DEFAULT '',  -- the store it went to, and its source there; empty for one kept here only
    space       TEXT NOT NULL DEFAULT '',
    source_id   TEXT NOT NULL DEFAULT '',
    said_in     TEXT NOT NULL CHECK (said_in IN ('chat', 'mail')),
    ref         TEXT NOT NULL,             -- chat/turn, or the message's thread/id
    stated      INTEGER NOT NULL DEFAULT 1,
    sensitive   INTEGER NOT NULL DEFAULT 0,
    seen_at     TEXT NOT NULL,
    true_from   TEXT NOT NULL,             -- YYYY-MM-DD
    true_until  TEXT NOT NULL DEFAULT '',
    replaced_by INTEGER NOT NULL DEFAULT 0,
    same_as     INTEGER NOT NULL DEFAULT 0, -- an earlier fact that says the same
    settled     INTEGER NOT NULL DEFAULT 0, -- compared with what was known before it
    UNIQUE (adapter, source_id, ref, words)
) STRICT;
CREATE INDEX memory_facts_by_source ON memory_facts(adapter, source_id);
CREATE INDEX memory_facts_unsettled ON memory_facts(settled, id);
