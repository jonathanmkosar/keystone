# P8-12. A model makes a schedule, and a task reads its own chat's artifacts

Status: done
Lane: agents
Depends on: P8-01, P8-03, P9-03
Owner gate: none
Scope: The owner's use of December 20, 2026: asked in a chat for a daily briefing at 8 in the morning, the agent had no tool that makes a schedule, started a background task that ran at once, and its task's chat could not read the runbook artifact saved in the chat it came from, nor find web_search. A tool the model makes a schedule with (`create_schedule`, under the normal approval rule) and one it lists them with (`list_schedules`); descriptions that send a time or a repeat to a schedule and work for now to a background task; `read_artifact` in a task's or a scheduled run's chat reads the artifacts of the chat it came from; and why web_search was not offered in the task's chat.
Proof: `go test ./internal/schedules ./internal/artifacts ./internal/connectors ./internal/app`; the quick gate and the full verify green.

See `docs/plan/PLAN.md` for the intent and `docs/plan/PARALLEL.md` for lanes and gates. Decision 1084.

## Plan

1. `internal/schedules/tool.go`: `create_schedule` (not read-only, Keystone's own words) and `list_schedules` (read-only), over `Scheduler.Create` and `Scheduler.List`; registered in `internal/app/tools.go`, the scheduler made before the turn runner; owned by the `scheduled` view; `start_background_task`'s description says it runs once, now. Words for the two steps on the web page.
2. `read_artifact` in a background task's chat, or a scheduled run's, also reads the artifacts of the chat it came from: the task's own chat, or the chat a schedule was made in by the tool (a new column, `schedules.from_chat_id`). Only that chat, in the person's own store; a sensitive artifact only into a held chat; outside content stays marked.
3. web_search in a task's chat: find why it was not offered, and fix it if it was not meant.

## Result

Done on December 20, 2026. The item has no owner gate, and the proof passes.

- **`create_schedule` and `list_schedules`** (`internal/schedules/tool.go`). A model makes a schedule through `Scheduler.Create`'s own checks: hourly, daily, weekdays, weekly or once, in the person's zone, with an optional model. It is not read-only, so it follows the normal approval rule: a card that names the schedule and when it runs, unless the person sets it to always. Its result says what was made, its id, its first run in words and how far off, and that the Scheduled screen changes it. `list_schedules` only reads. Both are the `scheduled` view's. The scheduler is made before the turn runner in `internal/app` so its tools are in the registry. `start_background_task` says it runs once, now, and sends a time or a repeat to `create_schedule`; the standing instructions said nothing that steered the other way. The web page names both steps.
- **A task reads the chat it came from's artifacts.** `read_artifact` in a background task's chat lists and reads the artifacts of the chat the task was started from; in a scheduled run's chat, those of the chat a model made the schedule in (`schedules.from_chat_id`, migration `20261220T230000`). Only that chat, from the person's own store; it changes none of them; a sensitive one only into a held chat; refused while that chat has read outside content the reading chat has not. A run of such a schedule carries the marks of the chat it was made in, as a task carries its chat's (`jobs.Options.CarryFrom`).
- **web_search in the task's chat.** It was offered in the task's first seven calls and then left out, with 21 other tools, in the same minute the Browser reads were refused as set to never: the person's policy never, read on every call of every chat alike, not a rule of tasks. Nothing was changed in what a task is offered. `load_tools`, asked for one of Keystone's own tools, now says it is Keystone's own and may be switched off in Settings, Approvals, instead of "no tool of your connectors". A test holds a task's chat to the tools of an ordinary chat.
- Tests: `internal/schedules/tool_test.go`, `internal/artifacts/from_test.go`, `internal/jobs/from_test.go`, `internal/connectors/connectors_test.go`, `internal/app/views_test.go`. Decision 1084; docs `schedules.md`, `artifacts.md`, `jobs.md`, `connectors.md`; the journal is agents 051.
