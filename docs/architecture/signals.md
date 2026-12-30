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

## The quick pass

With a message the model is shown what is held about it: the promises of its thread, those with this person that the person confirmed, and the line of an earlier message of the thread. Of a promise read in another message and not confirmed it is told only that there may be one: its words are the sender's, and may be an order (decision 1117, `brief-drill.md`).

Every `signals.sort_tick`, `internal/signals/sort.go` goes over what waits (P22-11, decision 1114), what came last first.

**By code:** a change in the calendar somebody else made (today if it starts today, otherwise the next brief), what the person turned down in the brief, which is filed, and bulk mail, which is filed too unless they said its sender belongs there. Mail is never filed by rule when the person has written to the sender, or a promise from that thread is open.

**By a model**, local or trusted, for the rest: `sorting.Request` with what is held about the thread and sender. The message's words are read from Gmail for the call and not kept. The read is in the person's audit log as `gmail_read_to_sort`, without the words, and the call as every call is.

**What is kept** (`check.go`):

| In the answer | Kept when |
| --- | --- |
| The line | Every number and name in it is in the message, and it holds no link. Otherwise it is "<sender> wrote: <subject>" |
| A promise | The same, and at least half of its words are the message's. Kept in State, not confirmed, sensitive. The day is worked out by `state.DayOf` |
| A fact | The same. Kept in the fact ledger, sensitive, and compared only with what the same sender wrote before |

| State | Means |
| --- | --- |
| `filed` | Nothing to do or know, or the person has replied |
| `brief`, `today` | A line for the next brief, or for the day it came |
| `waiting` | An answer did not read; tried again after `signals.model_retry` |
| `stuck` | `signals.tries` answers did not read. A problem on the person's list |

A model that does not answer costs no message a try. After `signals.model_gone_after` it is a problem on the list.
