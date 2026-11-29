-- Archived chats and pinned projects (P10-13). See docs/architecture/chat.md,
-- "Archived chats", and docs/architecture/projects.md, "Pinned projects".
-- internal/chat owns chats.archived; internal/projects owns projects.pinned.

-- archived sets a chat aside: it leaves the person's list of chats and the
-- table of every chat, and is kept with everything it holds. A new message
-- in it brings it back. The star is kept while it is archived.
ALTER TABLE chats ADD COLUMN archived INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0, 1));

-- pinned keeps a project in the side menu's Pinned group. An archived
-- project is never pinned: archiving one takes the pin off, and the check
-- holds the rule even against a write that forgets it.
ALTER TABLE projects ADD COLUMN pinned INTEGER NOT NULL DEFAULT 0 CHECK (pinned IN (0, 1) AND (pinned = 0 OR archived_at IS NULL));
