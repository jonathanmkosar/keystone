# 1100. A task can run every month

December 27, 2026 · agents lane, asked for by the owner

## The question

The owner asked for the Scheduled screens to match another assistant's, whose menu of repeats has Monthly. Keystone had hourly, daily, weekdays, weekly and once. How is a monthly task said, kept and run?

## The decision

- **A new kind, `monthly`, with `day`, 1 to 31, and `time`.** The form, the routes and `create_schedule` all take it.
- **A month without that day runs on its last day.** A task on the 31st runs on February 28.
- **It is kept without a change to the database.** The table's list of kinds is fixed by a check. A monthly task is kept as `once`, with its day of the month in `days`, which a one-time task leaves empty.
- **No custom repeats.** A pattern the form cannot show could be made only by a chat, and none has been asked for.

## Why

- A task on the 31st that skipped five months of the year would look broken. Rent, statements and reports are wanted at the end of the month.
- SQLite cannot change a check in place. Making the table again would delete every task's record of runs, as a run goes when its schedule does.
- A new migration would stop the binary before this one from opening the data, and switching back is how a bad release is undone. That binary reads a monthly task as a one-time one, so it runs at most once more. It never runs it daily.

## What it costs

- `kind` in the table is not the kind the person sees for a monthly task. `stored` and `scanSchedule` in `internal/schedules/store.go` are the only code that knows.
