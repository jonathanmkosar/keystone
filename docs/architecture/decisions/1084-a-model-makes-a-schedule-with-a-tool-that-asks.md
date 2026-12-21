# 1084. A model makes a schedule with a tool that asks, and a task reads its own chat's artifacts

December 20, 2026 · agents lane, P8-12

## The question

The owner asked the agent in a chat for a daily briefing at 8 in the morning. The agent had no tool that makes a schedule, only `start_background_task`, whose description said nothing of time. It saved a runbook as an artifact in the chat, started a background task titled with "Mon 8 AM", which ran at once, and told the owner to look for a scheduled-task option in his settings. The task's own chat then could not read the runbook: `read_artifact` reads only the artifacts of the chat it is called in, and a task works in a chat of its own.

## The decision

- **Two tools, `create_schedule` and `list_schedules`.** `create_schedule` takes a name, a prompt, a recurrence and an optional model, exactly what `POST /schedules` takes, and calls the same `Scheduler.Create`, so every check and limit holds and nothing else makes a schedule. `list_schedules` only reads.
- **`create_schedule` follows the normal approval rule.** It changes something (it makes work that runs later without the person), so it is not read-only: a card unless the person sets it to always. Nothing about the rule changed. It is Keystone's own words, so its result does not mark the chat as having read outside content.
- **The tools say which is for what.** `create_schedule`: anything at a time or on a repeat, after `list_schedules`. `start_background_task`: once, now; a time or a repeat is a scheduled task. The standing instructions said nothing that steered the other way, so they are unchanged.
- **The two tools are the `scheduled` view's.** A person without the Scheduled screen is offered neither, as a person without Agents is not offered `start_background_task`.
- **The result says when, in words, and where to change it.** The first run's day, time and how far off, in the person's zone, and that the Scheduled screen changes, pauses or deletes it. A model does not change or delete a schedule: that stays the person's, on the screen.
- **A task, and a scheduled run, read the artifacts of the chat they came from.** `read_artifact` in a background task's chat also lists and reads the artifacts of the chat the task was started from; in a scheduled run's chat, those of the chat the schedule was made in by `create_schedule` (kept on the schedule as `from_chat_id`; a schedule made on the screen has none). Only that one chat, in the same person's store, and only to read: `update_artifact` still changes only its own chat's. An artifact of that chat that is marked sensitive is given only when the reading chat is held for sensitive content too, and when that chat has read outside content the result is marked as outside content, so a changing step after it asks as it would there.

## Web search in the task's chat

The task's chat was not built with fewer tools. Its debug file shows its first seven model calls offered every tool the ordinary chat offered, `web_search` and `web_fetch` among them, less `propose_research` (offered only where someone can answer its card). From 21:21:56 to 21:22:49, in the owner's time, the tools offered fell from 39 to 18 in three steps: the Browser connector's, `web_search`, `web_fetch`, `weather_history`, `create_artifact`, `current_time`, `get_location` and `allow_task`. The only things that take one of Keystone's own tools out of a call are the person's policy "never" (`withoutNever`) and a view the person does not have (P15-04), and both are the person's, read afresh on every call of every chat, task or not; a policy is written only by `PUT /tools/{name}/policy` and by a card's Always, which can only set always. The browser reads refused at the same minutes were refused as set to never. So `web_search` was set to never then, through the Approvals screen, with the browser reads; nothing in a task leaves a tool out, and that is kept. What is changed: `load_tools`, asked for a tool that is Keystone's own, said it was "no tool of your connectors". It now says the tool is Keystone's own, needs no loading, and, when it is not offered, may be switched off in Settings, Approvals, which the agent says in one line. A test holds that a task's chat is offered every tool an ordinary chat of the person's is, `start_background_task` aside.

## What it costs

- A schedule a model made keeps the chat it was made in. Deleting that chat takes its artifacts with it, and a run then reads none, and says so as for any missing artifact.
- The run's prompt must still stand alone; the artifacts are a help, not its memory.
