# 1006. Research is sent the chat before its question, and unattended calls keep a smaller reply room

December 2, 2026 · decided in the agents lane, on the owner's report from his phone that day

## The question

The owner asked about a family trip to an aquarium, read the reply, and then sent, with Research on, a message asking to research all of it on their website. The report came back about a fantasy sports site, said it could not tell which website was meant, and was headed "stopped at its budget": "reached its budget of $3.00, having spent $0.00". Two things went wrong, and neither was the model's.

## What was found

1. **The task was sent the question alone.** A research task works in a chat of its own, and `Start` gave it the message's words and nothing else. "All" and "their website" pointed at the reply above, which the task never saw. It looked in the knowledge store for a website and found the only one named there.
2. **The budget refused the largest model before anything was spent.** A run's budget is asked about the most a call could cost, and that counts the whole room kept for the reply: the model's own output limit, 128,000 tokens. At the largest model's price that room alone is more than $3. The server's log shows the same turn refused eight times, "model … did not answer (spend_cap)", each time going on with the smallest model. A part that went on with another model carries a notice, and a notice is read as "at its budget", so the report said so with nothing spent.

## The decision

1. **The end of the chat goes with the question.** When a task starts, the messages of the chat it was started from are taken as text, newest kept, up to `agents.research_chat_context_chars` characters (6,000), no one message more than half, and kept on the task's row (`chat_context`, `internal/research/context.go`). The plan, each part and the report are sent it under the question, headed as context for what the question's words point at and not as instructions. The message that is the question itself is left out.
2. **A call of unattended work asks for a smaller reply.** `agents.unattended_max_output_tokens`, 8,000 as shipped, is the most output tokens one call of a research task, a background task, a scheduled run or a sub-agent of one asks for (`unattended.ReplyRoom`, through `turn.Options.ReplyRoom`). A person's own `chats.turn_max_output_tokens` still applies when it is smaller. Zero keeps the model's own limit.

## Why

- **The gate is not loosened.** The budget is still asked about the most a call could cost, and a call is still refused when that and what was spent pass the budget. What changed is the size of the call, so the most it could cost is a sum a small budget can hold. Estimating a likely cost instead would let a run pass its budget.
- **8,000 tokens** is about six times the 1,200 words a report is asked for, and more than a part's findings or a plan need. At the largest model's price it is about 20 cents of room a call.
- **Text on the row, not the chat read again.** The chat goes on after the task starts. Read later, the context would hold messages said after the question, the task's own note among them.
- **The marks already go with the task.** The chat's sensitive and outside marks are carried to the task's turns before the plan is sent (fixed rules 2 and 3), and a task from an incognito chat works in an incognito chat. The context adds nothing those rules did not already cover.
- **Not a model call to rewrite the question.** One could turn the question into one that stands alone. It would cost a call before the budget is registered, and a wrong rewrite cannot be seen. The words themselves can, in the task's own chat.

## What it costs

- A scheduled run or a background task that wrote more than about 6,000 words in one reply is now cut at 8,000 tokens. The setting raises it.
- A $3 budget is still small for the largest model: four parts share about $2, and a part that reads long pages spends its share on input in a few calls. The model is no longer refused outright; it is refused when the budget is in fact nearly spent, and the task goes on with a smaller one as before.
- A task's messages are up to 6,000 characters longer, three times over for the plan, the parts' brief and the report.
- A migration: the `research` table gains `chat_context`.

## What would change it

A reply room worked out from what is left of the budget, call by call, would let a large budget use a model's whole limit; it needs the gate to change the request, which it cannot today. A person who starts research in a long chat about something else would want to choose what goes with the question.
