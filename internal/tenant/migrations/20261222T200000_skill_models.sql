-- Phase 26, a skill's own model (decision 1098): the registry name of the
-- model the person wants its work done on. Empty is the chat's own.
ALTER TABLE skills ADD COLUMN model TEXT NOT NULL DEFAULT '';
