# The morning brief, goals and promises, problems

Folders: `internal/brief` (the brief, its loop and the routes), `internal/state` (goals and promises), `internal/problems` (what went wrong). The turn's side is `internal/turn/heard.go`, and the calendar's `internal/connectors/agenda.go` over `internal/google/agenda.go`. Decisions [1110](decisions/1110-goals-and-promises-are-heard-in-the-memory-passs-own-call.md) and [1111](decisions/1111-the-first-brief-is-written-by-code-and-rings-once.md).

Everything here is in the person's second file, `watch.db`: `state_items`, `problems`, `briefs`, `brief_items`, `brief_stopped`, `signal_wanted`, `signal_marks`.

## Goals and promises

What Keystone thinks the person is working toward, and what they promised or were promised. The person sees every one, and can correct, confirm, finish or drop it.

- **From chats.** The memory pass that reads a finished exchange is told, in the same call, to also list goals and promises (`brief.state_prompt`, while `brief.from_chats` is on). So it follows the memory pass's rules: none for an incognito chat, and content that is sensitive is read only by a model that may read it. The row is then marked sensitive.
- **The model gives words, code gives the day.** `state.DayOf` works out "Friday" or "the end of the month" from the day it was said on the person's own calendar. Words it does not know stay as words.
- **Nothing heard is taken as so.** It is unconfirmed until the person says yes or corrects it, and the brief puts it as a question.
- **Once.** A promise that says what an open, finished or dropped one says is not added. So one that was dropped is not raised again. No row is ever removed.
- **By hand.** The person adds, and what they add is confirmed.

## The brief

`brief.Keeper` looks every `brief.tick`, through `Install.Each`, for a person whose `brief.time` has come today in their time zone and who has no brief yet. A pause holds it. A server that was off writes it the same day when it is back, without the events that are over.

Code gathers it, in this order:

1. Today on their Google Calendar, all-day events first.
2. What is overdue, the newest first, then what is due within `brief.due_ahead` days.
3. What came in: each thing the quick pass kept (`docs/architecture/signals.md`) that no brief has had, what is for today first.
4. What was heard and waits for a yes or a no. Parts 2 to 4 have `brief.max_items` lines at most. The rest are kept with the brief and marked as left out.
5. Tomorrow on their calendar.
6. A sender Keystone turned down by itself.
7. The problems on their list.

**A model may order parts 2 to 4** (P22-13, decision 1115). From `brief.prepare_before` ahead of the time, a local or trusted model is given those lines, numbered, and answers with their order and what to leave out. One that does not answer is asked again every five minutes until the time comes. Then the brief is written with the order or without it.

| In the answer | What code does |
| --- | --- |
| A number it was not given, or one twice | Refuses the whole order |
| It leaves out something overdue or due | That line stands all the same |
| Its own words for a line | Used for what came in, when every name and number was in the line and there is no link |

The calendar's read is in the person's audit log as a tool call by `brief`. A calendar that does not answer is a problem on the list, and the brief is written without it. A person with none connected has no such lines and no problem.

What is pressed on a line:

| Press | What it does |
| --- | --- |
| Done | Closes the goal or promise. On a question, Yes confirms it. |
| Dismiss | Takes the line off this brief. On a question, No drops it. |
| Not again | Keeps it out of every later brief. For a repeated event, all of them. For what came in, the conversation or everything from that sender. For a question or tomorrow's calendar, every line of the kind. |
| Ask | Opens a chat that begins with the line, and with the message when it came by mail. Only a model that may read it answers there. |
| Undo | Takes back any of these. |

Refresh writes the day's brief again and keeps what was pressed.

A brief with a line in it sends one notice, of the kind `brief`: "Your morning brief is ready", with none of its words. Quiet hours do not stop it within an hour of `brief.time`, which the person set themselves; a later one waits on the page. An empty brief sends none.

**Turned down by itself.** `brief.dismiss_times` dismissals of one sender in `brief.dismiss_window` stop that sender. The next brief says so, with Bring back.

**What was left out.** The page lists the mail of three days that is in no brief, with who, about what and why. "Should have been here" puts a message in the brief and keeps every rule from filing its sender.

**Check the sorting** (P22-12, decision 1116). The person marks their newest fifty sorted messages: right, or where each should have gone. The sorting is good enough by the bar of the trial (`docs/architecture/sorting.md`): of the mail that belongs in a brief at most 1 in 20 was left out, and of the mail that does not at most 1 in 5 got in. The same page counts what was done with the briefs of fourteen days.

**During the day.** Something for today that comes after the brief is added to it, with one notice of the kind `today`: "Something needs you today", and not what. At most `brief.today_max` a day, and none in quiet hours.

## Problems

`problems.Raise` puts a thing on the person's list or counts it again, `problems.End` takes it off when it works again. They are on Operations under Needs attention and at the foot of the brief. Seen, on Operations, takes one off until it happens again. Raised today: `brief.calendar`, and `notify.send` for a notice Apple's service did not take.

## Routes

| Route | What |
| --- | --- |
| `GET /api/v1/brief` | A day's brief, today's when no `day` is given. |
| `POST /api/v1/brief` | Writes today's now, or again. |
| `POST /api/v1/brief/tap` | Done, dismissed, stopped, or empty to take it back. |
| `POST /api/v1/brief/ask` | Opens a chat about one line. |
| `GET /api/v1/brief/left`, `POST .../{message}/want` | The mail in no brief, and putting one in. |
| `GET`, `DELETE /api/v1/brief/check`, `POST .../{message}` | The sorted messages to judge, a mark, and starting again. |
| `GET /api/v1/brief/stopped`, `DELETE .../{about}/{ref}` | What was stopped, and letting it back in. |
| `GET`, `POST /api/v1/state`, `PATCH .../{item}` | The goals and promises. |
| `DELETE /api/v1/operations/problems/{problem}` | Takes a problem off the list. The report has the list. |

All but the last are the view `brief`. A person without it gets no brief.
