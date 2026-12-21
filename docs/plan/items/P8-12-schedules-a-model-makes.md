# P8-12. A model makes a schedule, and a task reads its own chat's artifacts

Status: doing (agents)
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
