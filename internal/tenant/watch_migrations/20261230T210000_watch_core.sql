-- The second file's own note of whose it is and what it is (P22-02). A
-- table the watch package keeps for a person goes in a file after this one.
CREATE TABLE watch_meta (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
) STRICT, WITHOUT ROWID;
