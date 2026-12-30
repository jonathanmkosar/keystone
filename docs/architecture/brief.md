# The morning brief, goals and promises, problems

Folders: `internal/brief` (the brief, its loop and the routes), `internal/state` (goals and promises), `internal/problems` (what went wrong). The turn's side is `internal/turn/heard.go`, and the calendar's `internal/connectors/agenda.go` over `internal/google/agenda.go`. Decisions [1110](decisions/1110-goals-and-promises-are-heard-in-the-memory-passs-own-call.md) and [1111](decisions/1111-the-first-brief-is-written-by-code-and-rings-once.md).

Everything here is in the person's second file, `watch.db`: `state_items`, `problems`, `briefs`, `brief_items`, `brief_stopped`.

## Goals and promises

What Keystone thinks the person is working toward, and what they promised or were promised. The person sees every one, and can correct, confirm, finish or drop it.

- **From chats.** The memory pass that reads a finished exchange is told, in the same call, to also list goals and promises (`brief.state_prompt`, while `brief.from_chats` is on). So it follows the memory pass's rules: none for an incognito chat, and content that is sensitive is read only by a model that may read it. The row is then marked sensitive.
- **The model gives words, code gives the day.** `state.DayOf` works out "Friday" or "the end of the month" from the day it was said on the person's own calendar. Words it does not know stay as words.
- **Nothing heard is taken as so.** It is unconfirmed until the person says yes or corrects it, and the brief puts it as a question.
- **Once.** A promise that says what an open, finished or dropped one says is not added. So one that was dropped is not raised again. No row is ever removed.
- **By hand.** The person adds, and what they add is confirmed.

## The brief

`brief.Keeper` looks every `brief.tick`, through `Install.Each`, for a person whose `brief.time` has come today in their time zone and who has no brief yet. A pause holds it. A server that was off writes it the same day when it is back, without the events that are over.

It is written by code. No model is asked. In order:

1. Today on their Google Calendar, all-day events first.
2. What is overdue, the newest first, then what is due within `brief.due_ahead` days.
3. What was heard and waits for a yes or a no. Parts 2 and 3 have `brief.max_items` lines at most.
4. Tomorrow on their calendar.
5. The problems on their list.

The calendar's read is in the person's audit log as a tool call by `brief`. A calendar that does not answer is a problem on the list, and the brief is written without it. A person with none connected has no such lines and no problem.

What is pressed on a line:

| Press | What it does |
| --- | --- |
| Done | Closes the goal or promise. On a question, Yes confirms it. |
| Dismiss | Takes the line off this brief. On a question, No drops it. |
| Not again | Keeps it out of every later brief. For a repeated event, all of them. |
| Undo | Takes back any of these. |

Refresh writes the day's brief again and keeps what was pressed.

A brief with a line in it sends one notice, of the kind `brief`: "Your morning brief is ready", with none of its words. Quiet hours do not stop it within an hour of `brief.time`, which the person set themselves; a later one waits on the page. An empty brief sends none.

## Problems

`problems.Raise` puts a thing on the person's list or counts it again, `problems.End` takes it off when it works again. They are on Operations under Needs attention and at the foot of the brief. Seen, on Operations, takes one off until it happens again. Raised today: `brief.calendar`, and `notify.send` for a notice Apple's service did not take.

## Routes

| Route | What |
| --- | --- |
| `GET /api/v1/brief` | A day's brief, today's when no `day` is given. |
| `POST /api/v1/brief` | Writes today's now, or again. |
| `POST /api/v1/brief/tap` | Done, dismissed, stopped, or empty to take it back. |
| `GET /api/v1/brief/stopped`, `DELETE .../{about}/{ref}` | What was stopped, and letting it back in. |
| `GET`, `POST /api/v1/state`, `PATCH .../{item}` | The goals and promises. |
| `DELETE /api/v1/operations/problems/{problem}` | Takes a problem off the list. The report has the list. |

All but the last are the view `brief`. A person without it gets no brief.

## Not yet

Mail, a model that orders the lines, and the count of what was left out come with P22-10 to P22-14.
