-- Research asks at its budget (decision 1007). A call the budget of a task's
-- run would refuse waits while the person is asked whether to add to the
-- budget and go on, or to finish with what the task has.
--
-- budget_ask is the state of the ask: '' for none, 'waiting' while calls
-- wait for the answer, 'declined' once the person chose to finish, or did
-- not answer in time, after which the task does not ask again.
-- budget_ask_waiting is the request ids of the runs whose calls wait, as a
-- JSON list, and budget_ask_why the refusal that is shown with the
-- question. budget_added_micros is what the answers have added to the
-- budget the task started with, in millionths of a US dollar.
ALTER TABLE research ADD COLUMN budget_ask TEXT NOT NULL DEFAULT '' CHECK (budget_ask IN ('', 'waiting', 'declined'));
ALTER TABLE research ADD COLUMN budget_ask_waiting TEXT NOT NULL DEFAULT '';
ALTER TABLE research ADD COLUMN budget_ask_why TEXT NOT NULL DEFAULT '';
ALTER TABLE research ADD COLUMN budget_added_micros INTEGER NOT NULL DEFAULT 0;
