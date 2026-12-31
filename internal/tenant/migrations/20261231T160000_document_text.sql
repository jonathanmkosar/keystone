-- The text of a document (P9-07): docs/architecture/uploads.md.
--
-- text_read says whether a document's text was looked for. A document kept
-- before this is read the first time a call wants it. unread says, in words
-- a person can read, why none was found: a scan, a lock, a broken file.
ALTER TABLE uploads ADD COLUMN text_read INTEGER NOT NULL DEFAULT 0;
ALTER TABLE uploads ADD COLUMN unread TEXT NOT NULL DEFAULT '';
