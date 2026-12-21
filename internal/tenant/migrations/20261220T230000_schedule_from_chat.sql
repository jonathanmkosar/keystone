-- A schedule a model made with create_schedule keeps the chat it was made
-- in (decision 1084): each run's chat carries that chat's marks, and its
-- read_artifact reads that chat's artifacts too. Empty for a schedule made
-- on the Scheduled screen or through the routes. internal/schedules owns
-- the column.
ALTER TABLE schedules ADD COLUMN from_chat_id TEXT NOT NULL DEFAULT '';
