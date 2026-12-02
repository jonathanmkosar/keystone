-- Sign-in through Cloudflare Access (P2-06): a session may now be opened
-- by a verified Access token, and says so in its method, so the list of
-- signed-in devices and the audit log tell it from a password's.
--
-- SQLite cannot change a CHECK, so the sessions table is made again, as
-- 20261124T210000 made it and 20261127T170000 left it, with the third
-- method. Every session is carried over: nobody is signed out.
CREATE TABLE signin_sessions_new (
    id         TEXT PRIMARY KEY,
    token_hash BLOB NOT NULL UNIQUE,
    method     TEXT NOT NULL CHECK (method IN ('password', 'passkey', 'cloudflare-access')),
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
) STRICT;
INSERT INTO signin_sessions_new(id, token_hash, method, created_at, expires_at)
    SELECT id, token_hash, method, created_at, expires_at FROM signin_sessions;
DROP TABLE signin_sessions;
ALTER TABLE signin_sessions_new RENAME TO signin_sessions;
