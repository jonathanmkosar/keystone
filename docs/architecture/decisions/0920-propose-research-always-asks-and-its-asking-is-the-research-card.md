# 0920. propose_research always asks, and its asking is the research card

November 29, 2026 · decided in P8-08

## The question

The spec says `propose_research`'s approval policy is always `ask`, since it starts nothing itself and so there is nothing for "always" to allow. The approval policy (P7-02) asks with an approval card, then runs the tool on the person's yes. Research already asks with its own card (P8-07). Should the call show an approval card, then the research card? Should the tool run, and what would running it mean? And how does "always ask" hold without changing `approval.Decide`, which is not to change?

## The decision

- **One card: the research card is the asking.** A call of `propose_research` shows no approval card. The turn makes P8-07's card for it, with its plan made first, and the person's answer on the card (Start research, Edit plan, Just answer) is what happens next.
- **`approval.Decide` is given the policy `ask` for it, whatever the person set**, except `never`, which stays `never` (the tool is not offered, and a call is refused). Decide is unchanged and says ask; `approveStep` then plans the call as a proposal instead of writing an approval row. This is the same move P10-10 made for a site set to Ask first.
- **The policy route refuses `always` for it**, with a sentence that says why, so the approvals screen never shows a policy that changes nothing. Its default is `ask`, as any tool's that is not read-only.
- **The registry never runs it.** The tool is not read-only and no approval is ever made for it, so `tools.Run` refuses it before its function. The turn answers its call with `Registry.Decline`, which writes the same two audit entries any call gets, the second `refused`, with Keystone's words: "Not run by itself: research on this question is proposed to the person on a card…". Research starts only through the card's own route, which the person calls.

## Why

- **Two cards for one decision would ask twice**, and the first card ("Run propose_research?") would say less than the second. The research card already shows the plan, the budget, the time and why, and already never starts anything without an answer (decision 0801).
- **What the tool leads to is starting background work**, which decision 0295 says asks. Here it always asks, because the person cannot set it otherwise, and content the agent read cannot make it start: a page that tells the agent to propose research gets the person a card, nothing more.
- **Decide, `Check`, `CheckCall` and the fixed rules check stay as they are.** The rule for this tool is expressed in what the turn gives Decide, and the registry's guard refuses the tool in any path that forgets it.

## What it costs

- The tool's result is an error result ("not run") to the model, and the step row on the screen reads "on the card" rather than "failed", from the server's words (`proposedWords.ts`).
- A person cannot let the agent start research without asking. That is the brief's choice (no automatic starts); a later setting could change it, with a decision of its own.
