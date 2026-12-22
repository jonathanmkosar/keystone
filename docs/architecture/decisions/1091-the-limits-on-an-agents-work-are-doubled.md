# 1091. The limits on an agent's work are doubled

December 21, 2026 · agents lane, P7-01

## The question

A reply stopped at its step limit. The owner: "we should double all those for user experience", and "let's err on liberal and user experience versus some cautious very terrible experience".

## The decision

The shipped defaults that stop or cut an agent's work are doubled. Each is still a setting.

| Setting | Was | Is |
| --- | --- | --- |
| `chats.turn_max_steps` | 20 | 40 |
| `chats.turn_queue_max` | 5 | 10 |
| `agents.task_max_rounds` | 6 | 12 |
| `agents.task_open_max` | 3 | 6 |
| `agents.task_budget_usd`, `agents.schedule_budget_usd` | 1 | 2 |
| `agents.subagents_per_turn` | 6 | 12 |
| `agents.subagent_max_steps` | 8 | 16 |
| `agents.subagent_budget_usd` | 0.25 | 0.5 |
| `agents.subagent_result_max_chars` | 4000 | 8000 |
| `agents.subagent_timeout` | 30m | 1h |
| `agents.research_open_max` | 2 | 4 |
| `agents.research_max_rounds` | 6 | 12 |
| `agents.unattended_max_output_tokens` | 8000 | 16000 |
| `agents.tool_timeout` | 60s | 2m |
| `agents.tool_result_max_chars` | 20000 | 40000 |
| `agents.web_search_timeout` | 15s | 30s |
| `agents.web_fetch_timeout` | 20s | 40s |
| `agents.web_fetch_max_chars` | 12000 | 24000 |
| `agents.connector_connect_timeout` | 20s | 40s |
| `agents.connector_max_tools` | 64 | 128 |
| `agents.load_tools_max` | 16 | 32 |
| `agents.read_chat_max_messages` | 40 | 80 |
| `agents.step_review_timeout` | 30s | 1m |
| `agents.step_review_said_max_chars` | 8000 | 16000 |
| `agents.step_review_input_max_chars` | 6000 | 12000 |

`agents.task_leave_lasts`, how long Skip the review holds, goes from 30 minutes to 2 hours.

**Left as they were:** the monthly cap (`usage.monthly_cap_usd`), which holds over all of these; a research task's budget, which asks to go on when it is reached; and the limits of outside services, which are theirs.

## What it costs

A run that goes wrong can spend twice as much before it stops, and a longer tool result takes more of a small local model's window. A person who set one of these keeps their own value.
