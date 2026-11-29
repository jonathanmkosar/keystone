-- A person's switch for one of the admin's connectors in one chat (P7-10).
-- The admin's connectors are kept in data/admin/connectors.db, not here, so
-- this table names a connector by its name alone, with no reference to the
-- person's own connectors table; a person's own connector never takes the
-- name of one of the admin's they get. The rows go with the chat.
CREATE TABLE chat_shared_connectors (
    chat_id     TEXT NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
    connector   TEXT NOT NULL,
    switched_on INTEGER NOT NULL CHECK (switched_on IN (0, 1)),
    updated_at  TEXT NOT NULL,
    PRIMARY KEY (chat_id, connector)
) STRICT, WITHOUT ROWID;
