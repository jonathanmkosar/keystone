# Brief: research when it is needed

Type: change (adds to P8-04, research mode)
Requester: the owner
Owner: the owner
Status: clear (two answers assumed)
Last updated: November 28, 2026

## The ask

"Can we do this without the user having to declare it? At the very least, if they want to declare it, that's fine. But if a situation should have deep research or research, we should also either just do it or ask the user." The owner chose: suggest and ask, and escalate in the middle of a reply.

## The problem

Research mode starts only when the person switches Research on before sending. A question that needs research gets a quick answer unless the person thought to ask for more. After a report, a follow-up is an ordinary reply: the report is never brought up to date.

## Done looks like

- Keystone notices when a message needs research and asks, on a card that shows the plan, the budget and about how long it will take: Start research, Just answer, or Edit plan.
- An agent that finds in the middle of a reply that a question is bigger than a few searches proposes research on the same card.
- The Research switch still works, for a person who wants to say so up front.
- After a report, a follow-up is answered from the report, extends the report as a new version of the same document, or starts new research. (Assumed.)
- Research never takes every slot on the local machine, so live chat is not stuck behind it. (Assumed.)

## Out of scope

- Starting research with no question asked. The owner did not choose automatic starts under a limit; that can come later as a setting.

## Constraints

- Research costs: every start shows its budget first, and the budget and the monthly cap still hold (decision 0522).
- Starting research is starting background work: it follows the approval policy (decision 0295, "starting a task asks").
- The suggestion comes from the decision model the router already calls; no second call is made for it.

## What already exists

- Research mode (P8-04): a plan turn, a sub-agent per part, a cited report saved as a Markdown artifact, a budget of $3, run in the background (`docs/architecture/research-mode.md`). The switch goes off after one message.
- The router's verdict (P14-03): a decision model asked typed questions about each message before its call.
- Unattended work on Auto (P14-06).
- Artifacts keep versions (P9-03).

## Decisions

| Decision | Why | Hard to reverse? | Owner |
|---|---|---|---|
| Settled. Keystone suggests research and asks; an agent can propose it in the middle of a reply (the owner, November 28, 2026) | The person decides, without having to know in advance | No | the owner |
| Assumed. A follow-up after a report is sorted three ways: answered from the report, extending it as a new version, or new research | A report that can be brought up to date is worth more than a stack of reports | No | the owner |
| Assumed. Research uses at most `research.local_slots` (1) of the local machine at once; parts beyond it go to the next step of the ladder | Live chat on the local model is never stuck behind research | No | the owner |

## Log

- November 28, 2026: written after comparing Claude's Research, ChatGPT's and Gemini's Deep Research with Keystone's research mode.
