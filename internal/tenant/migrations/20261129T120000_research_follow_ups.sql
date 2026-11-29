-- Follow-ups on a research report (P8-09). See
-- docs/architecture/research-mode.md, "Follow-ups on a report".

-- A research task that extends a report: a small research pass, made for
-- the card, whose findings are written into the same report as a new
-- version. extends is the task whose report it builds on (the one that
-- wrote it, or the last that extended it), extend_artifact_id the report's
-- artifact in the chat, extend_version the version read when the task
-- started, extend_title that version's title, and extend_base its text, so
-- the plan, the report step and the new version all build on the same text.
-- All empty for any other task.
ALTER TABLE research ADD COLUMN extends TEXT NOT NULL DEFAULT '';
ALTER TABLE research ADD COLUMN extend_artifact_id TEXT NOT NULL DEFAULT '';
ALTER TABLE research ADD COLUMN extend_version INTEGER NOT NULL DEFAULT 0;
ALTER TABLE research ADD COLUMN extend_title TEXT NOT NULL DEFAULT '';
ALTER TABLE research ADD COLUMN extend_base TEXT NOT NULL DEFAULT '';
