# The signal inbox

What is new in each person's mail and calendar, asked for every two minutes and written down once (P22-10, `internal/signals`). The morning brief reads it. Nothing here asks a model, and nothing is changed at Google.

## What is asked

| Source | How |
| --- | --- |
| Gmail | The mailbox's history since the marker of the last time. When Google no longer keeps the marker, which it does for about a week, the last `signals.catch_up_days` are read again |
| Calendar | The next `signals.calendar_ahead` days, compared with how they were the last time (decision 1112) |

The first time, `signals.first_days` of mail is read back, up to `signals.first_most` messages, and the calendar is only noted: what is already on it is not news.

A person's own connectors are used, as `connectors.Options.GoogleReader` opens them. Someone who has not connected Google, switched the connector off, set `signals.on` off, paused their agents or does not have the brief is not asked for.

## What is kept

In the person's second sealed file, `watch.db`:

- `signals`: a row for each message or change, with the source's own id, which is there once whatever happens. Mail has who, when, the subject, Gmail's labels and its short snippet. **A message's own words are not kept.** A calendar change has its line written by code: what it is now and what it was.
- `signal_events`: the calendar as it was last read.
- `signal_sources`: the marker, when it last answered, and how often it failed.

A row goes after `signals.keep_for`, except one that waits for a model.

Drafts, chats, spam and the bin are left out. An event the person declined is not told of. A repeated event is one row, not one for each time.

## A stop, a failure

The new marker is kept only when every message before it is. A stop halfway asks for the same ones again, and none is written twice.

A source that fails is one problem on the person's list and does not stop the other source or the next person. It is left alone for twice as long each time, up to an hour, and the problem ends by itself when it answers.

## The record

An ask that brought something or failed is one line in the person's audit log. Asks that brought nothing are one line an hour, with how many there were.
