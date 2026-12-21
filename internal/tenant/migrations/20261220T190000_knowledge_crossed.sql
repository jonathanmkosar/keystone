-- What a person's built-in knowledge store has sent to their Waymarks
-- (P12-01). See docs/architecture/knowledge-crossing.md.
-- internal/knowledge/crossing owns the table.

-- One row for each page or source of the built-in store that went across
-- as a Waymarks source: the instance it went to, a digest of what was sent,
-- and the id Waymarks gave it. A second crossing sends only what has no
-- row, or whose digest changed, and that as a source replacing source_id.
-- The row is written after Waymarks answered, so a stop in between sends
-- the item once more and never loses one.
CREATE TABLE knowledge_crossed (
    address   TEXT NOT NULL CHECK (address <> ''),
    kind      TEXT NOT NULL CHECK (kind IN ('page', 'source')),
    item_id   TEXT NOT NULL CHECK (item_id <> ''),
    digest    TEXT NOT NULL,
    source_id TEXT NOT NULL CHECK (source_id <> ''),
    sent_at   TEXT NOT NULL,
    PRIMARY KEY (address, kind, item_id)
) STRICT, WITHOUT ROWID;
