# 1007. Research asks at its budget before a call is refused

December 2, 2026 · decided in the agents lane, on the owner's ask that day

## The question

A research task that reached its budget went on with a smaller or local model, or stopped, and said so in its report. The owner asked for a way to override the budget: when a task is over it, he should be able to approve it running on. Where is he asked, what does a yes do, and what happens when nobody answers?

Three shapes were put to him: ask in the chat and continue; a button on the finished report that picks the work back up; a switch that never stops at the budget. He chose the first.

## The decision

**A call the budget of a research task's run would refuse waits, and the task's card asks.** `research.BudgetGate` wraps the turn's gate (`internal/research/budgetask.go`, wired in `internal/app`). When the budget's gate refuses a call of a task's own turn or of one of its parts, the call is held, the task's row is marked as asking, and the card in the chat shows the question with two answers:

- **Add more and continue.** The task's budget is raised by `agents.research_budget_add_usd`, $5 as shipped. The runs whose calls were waiting share it evenly, and each call is asked of the gate again. If it still does not fit, the task asks again.
- **Finish with what it has.** The waiting calls are refused, exactly as before there was an ask: the task goes on with a smaller or local model, or writes its report from what it has. It does not ask again.

No answer within `agents.research_budget_ask_wait`, 30 minutes as shipped, is taken as the second. `agents.research_budget_ask` switches the ask off for a person, who then gets the earlier behaviour at once. The answer is `POST chats/{id}/research/{research}/budget` with `{"answer": "add"}` or `{"answer": "finish"}`.

## Why

- **The gate is not loosened.** No call is sent that the budget's gate did not let through. A yes raises the budget, which the person set and may raise; then the same gate is asked again. Nothing estimates, and nothing skips the check.
- **At the moment it matters.** A button on the finished report would run the work a second time and pay for the plan and the parts again. A task that waits has lost nothing.
- **Not a switch that never stops.** The budget exists because a task can run away. A person who wants more says so each time, in sums they chose.
- **The monthly cap is not asked about.** It is asked first and its refusal never reaches this gate. It is the person's own ceiling on everything, and a task's card is the wrong place to lift it.
- **Finish is sticky, and so is silence.** A task whose person said finish, or did not answer, would otherwise ask at every call that follows and wait half an hour each time.
- **One ask for the task, not one for each part.** Parts run side by side and reach their shares together. They wait under one question, and one answer serves them all.

## What it costs

- A task nobody is watching waits up to half an hour before it finishes with what it has. The setting shortens it, and the switch turns the ask off.
- What a yes adds is split between the runs that were waiting at that moment. A part that reaches its share a minute later asks again.
- A migration: the `research` table gains `budget_ask`, `budget_ask_waiting`, `budget_ask_why` and `budget_added_micros`.
- The card's ask has no mockup. It is drawn from the tokens, like the rest of the research card, and is provisional on the owner's look.

## What would change it

A notification on the phone when a task asks, so the half hour is not spent unnoticed. The same ask for background tasks and scheduled runs, if the owner wants it there too: the gate is written for research tasks only.
