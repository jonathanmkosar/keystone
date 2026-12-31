-- The list of signed-in devices (P2-07). See docs/architecture/signin.md.
--
-- device says in words what a session was opened on, such as "Safari on
-- iPhone": made from the browser's own name for itself, which is not kept.
-- last_seen_at is when the session was last used, to the nearest
-- signin.seen_every. Both are empty for a session older than this file,
-- until it is next used.
ALTER TABLE signin_sessions ADD COLUMN device TEXT NOT NULL DEFAULT '';
ALTER TABLE signin_sessions ADD COLUMN last_seen_at TEXT NOT NULL DEFAULT '';

-- A phone takes notices for as long as the session it was added with. The
-- column is empty for a phone added before this file, until the app next
-- adds itself, which it does each time it starts.
ALTER TABLE notify_devices ADD COLUMN session_id TEXT NOT NULL DEFAULT '';
CREATE TRIGGER signin_session_ends_its_notices AFTER DELETE ON signin_sessions
BEGIN
    DELETE FROM notify_devices WHERE session_id <> '' AND session_id = OLD.id;
END;
