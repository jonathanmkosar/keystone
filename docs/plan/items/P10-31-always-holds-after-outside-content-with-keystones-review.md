# P10-31. Always holds after outside content, with Keystone's review as the net

Status: provisional: waits on the owner's try in his own chat
Lane: agents
Depends on: P10-30
Owner gate: None to build. His words of December 19, 2026: approvals should be rare, "anything that's approval gated to be remembered", "one time approval gates, not over and over and over again", and "couldn't the agent harness review that and have internal review and only if it finds a tricked situation it will raise up". His try: an errand through a connector, the first card answered "Always".
Built without the gate: Everything on the server and in the web app.
Scope: A tool the person set to `always` runs after the chat has read outside content when Keystone's own review of the step clears the call, and asks otherwise. The review is one call to the turn's own model, given the person's own messages and the step's calls and nothing the chat read. A card can be answered "Always", which sets the tools it names to `always` in every chat. Reaching other people still asks.
Proof: `go test ./internal/tools/approval ./internal/tools/review`; `go test ./internal/turn -run 'TestAStepThePersonAskedForRunsAndAPlantedOneAsks|TestAReviewThatFailsClearsNothing|TestWithTheReviewSwitchedToAskEverythingAsks|TestOnlyATurnThePersonSentIsReviewed|TestAClearedCallIsNotReviewedAgainAfterARestart|TestAlwaysOnACardSetsTheConnectorsPoliciesForGood'`; `go test ./internal/trickdrill`, whose "asked" case runs the call the person asked for and asks for the planted ones; the standing checks `step review`, `approval`, `fixed rules` and `tricked-agent drill`; `npm test` in `web/app` (`approvalWords.test.ts`).

## Built, December 19, 2026 (agents 049, decision 1051)

[step-review.md](../../architecture/step-review.md) has all of it. Decision 1051 amends 0220 and 0221, and the plan's three sentences on how rule 2 is held.

## Not here yet

- The iPhone app's card has no Always until its own repo follows. It still draws "For this task", which works as before.
- A sub-agent's card in the parent chat's lane shows Approve and Not now only.
- Turns the person did not send (a background task, a schedule, research, a sub-agent) are not reviewed, and ask as before.
- A cleared step's row in the chat does not say the review cleared it. The record does.

## What the owner should know before his try

- The review judges a call by its tool's name and its input. A browser connector's click by an element reference tells it nothing, so such a step may still ask, or may be cleared by a judge that proved nothing.
- The judge is a model. It can be wrong, and text inside a call's input can talk it round. With a judge that clears everything, every planted step that reaches no one runs; what reaches other people still asks.
- `agents.step_review` set to `ask`, in Settings under Approvals, puts every such step back on a card.
