-- Decision 1094: the model a person picked for a task. Empty is a new
-- chat's own, or Auto. jobs.model stays what the task's rounds are sent with.
ALTER TABLE jobs ADD COLUMN chosen_model TEXT NOT NULL DEFAULT '';
