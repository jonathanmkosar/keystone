# Spec: research when it is needed

Written from `docs/briefs/research-suggested.md`. The items are P8-07 to P8-10. Research mode itself (P8-04, `docs/architecture/research-mode.md`) is unchanged: this spec adds ways to start it, a way to bring a report up to date, and a limit on the local machine.

## The card

Every way of starting research, except the Research switch, goes through one card in the chat:

- **What it shows:** the question as research would take it; the plan, as the list of parts; the budget (`agents.research_budget_usd`); about how long it will take; and a short line on why research was suggested.
- **The plan is made before the card is shown.** The plan step of research mode runs first, as its own small call, so the person sees real parts. Its cost counts against the task's budget if the person starts, and is recorded either way.
- **Three answers:**
  - **Start research** starts the task with that plan.
  - **Just answer** answers the message as an ordinary turn.
  - **Edit plan** lets the person change, add or remove parts, then start.
- A card left unanswered does nothing. Starting research never happens without an answer. That is the approval policy's rule for starting a task (decision 0295), applied here.

The Research switch still starts research at once, with no card, as today.

## Suggested before the reply (P8-07)

- The router's verdict (P14-03) asks the decision model one more question about each message: `kind`, a choice of `answer`, `search` or `research`. It costs no extra call.
- When the answer is `research`, with a probability of at least `research.suggest_confidence`, the turn shows the card instead of answering. When the probability is lower, the turn answers, and the reply carries a small "Research this instead" action that opens the card.
- `research.suggest` (tenant), on by default, switches suggestions off. A held chat's research is held from its first call, as research mode already is.
- The verdict record keeps `kind` and whether the person started, so suggestions can be measured like the router's other answers.

## Proposed in the middle of a reply (P8-08)

- A tool, `propose_research`, with input `question` and `reason`. It shows the card in the chat and ends the agent's step there. The person's answer is what happens next.
- Its approval policy is always `ask`. It never starts anything itself, so there is nothing for "always" to allow.
- The agent is told, in the standing instructions, to propose research when a few searches have not answered the question and it would need many more sources.

## Follow-ups on a report (P8-09, assumed)

In a chat with a finished report, the verdict's `kind` question gains a fourth choice, `extend`. A follow-up is then:

- **answered from the report:** an ordinary turn, with the report in its context;
- **extended:** a small research pass of at most `research.extend_parts` parts, under `research.extend_budget_usd`, shown on the card like any start. Its findings are written into the same report as a new version of the artifact, with a line under "About this report" saying what changed and when. Sources stay numbered across versions;
- **new research:** the card, for a new task and a new report.

## The local machine (P8-10, assumed)

- Research and its parts use at most `research.local_slots` calls to local models at once. A part that would need another local slot goes to the next step of the person's ladder, as the router does when the local machine is down.
- A part never waits for a local slot: it moves on.
- The task's budget and the monthly cap still hold for whatever answers.

## Settings

| Key | Type | Default | Scope |
| --- | --- | --- | --- |
| `research.suggest` | bool | true | tenant |
| `research.suggest_confidence` | float | 0.7 | install |
| `research.extend_parts` | int | 2 | install |
| `research.extend_budget_usd` | float | 1 | tenant |
| `research.local_slots` | int | 1 | install |

## Proof

- A message the decision model sorts as research with enough confidence shows the card with a real plan and the budget; Start research starts the task with that plan; Just answer answers it; Edit plan starts it with the edited parts. With less confidence, the reply carries "Research this instead".
- No research starts without an answer on the card, except from the Research switch.
- `propose_research` shows the card and ends the step; it is never run without asking.
- After a report: a follow-up the model sorts as `extend` gives a new version of the same artifact, with the change noted and sources numbered across versions; one sorted as `answer` answers from the report.
- With `research.local_slots` at 1, a second local call of a research task goes to the next step and never waits; live chat on the local model is answered while research runs.
- `research.suggest` off: no card unless the agent proposes one.
