# 0801. A card's task is an ordinary research task that waits after its plan

November 28, 2026 · decided in P8-07

## The question

The card shows the plan before anything starts, and "the plan step of research mode runs first, as its own small call ... Its cost counts against the task's budget if the person starts, and is recorded either way" (the spec, "The card"). Where does that plan live while the card waits, and what is a card that is never answered?

## The decision

- **A card's task is a research task**, written by `research.Runner.Start` like any other, with `card = waiting` and how it was offered (`card_offer`), the turn (`card_turn_id`), its verdict (`verdict_id`) and the verdict's probability. Its own chat, request id, unattended run with the whole budget, and plan step are a task's own.
- **Once the plan is read the task waits**: its goroutine sees `card = waiting` at the parts stage and returns, writing nothing; `Recover` starts it again only for it to return. The task's status stays `running` and the API says "Waiting for your answer".
- **A waiting card is not open**: `open()` leaves out `card = 'waiting' AND stage = 'parts'`, so unanswered cards never use up `agents.research_open_max`. A card whose plan is still being made counts, since its plan is spending.
- **Start research** checks the open count, writes the plan (the one made, or the person's), sets `card` to `started` or `edited`, and starts the goroutine: the task goes on to its parts as a task the switch started does, with the same split of its budget.
- **Just answer** sets `card = answered` and ends the task as `stopped` with no note, stopping a plan still being made. The goroutine returns before it could write a note.
- **No new status.** The `research.status` column has a check on its values, and widening it means rebuilding the table, which another lane's migration could lose a column to. `card` is a column of its own.

## Why

- **The plan is research mode's plan**, by its own prompt, turn and budget, so what the person sees is what will run, and the plan's cost is where the task's costs are.
- **An unanswered card does nothing**, which is the approval policy's rule for starting a task (decision 0295): nothing beyond the plan runs, nothing polls, and nothing counts against the person's tasks.

## What it costs

- A card's plan spends before the person answers: on a hosted model, a few cents of the task's budget, recorded under its request id and shown on Usage, whether or not research starts.
- An unanswered card's task and its own chat stay, as every task's own chat does (the owner's question on sub-agent chats covers them).
- A task answered while its plan was being made may end with the progress "Stopped" rather than "Answered instead", when its goroutine closed the stopped plan first. Its `card` is `answered` either way, and it writes no note.
