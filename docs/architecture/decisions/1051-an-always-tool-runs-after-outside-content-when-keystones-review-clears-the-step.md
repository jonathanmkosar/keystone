# 1051. An Always tool runs after outside content when Keystone's review clears the step

December 19, 2026 · asked for by the owner

## The question

Since P7-02 a tool that changes something asked at every step once its chat had read outside content, whatever the person had set (decisions [0220](0220-the-rule-decides-each-call-and-an-approval-covers-one-call.md) and [0221](0221-outside-content-marks-the-chat.md)). A connector's results are outside content, so for a connector "Always" was worth one call. A leave for a task (decisions [1043](1043-one-answer-covers-a-task-and-only-the-persons-own-answer-gives-it.md) and [1050](1050-a-card-can-be-answered-for-the-task-and-covers-the-calls-connector.md)) helps for half an hour in one chat.

The owner's words on December 19, 2026: approvals should be rare; "anything that's approval gated to be remembered", "one time approval gates, not over and over and over again"; and, asked whether Always should hold after outside content, "couldn't the agent harness review that and have internal review and only if it finds a tricked situation it will raise up". He said yes to that.

## The decision

**A tool the person set to `always` runs after outside content when Keystone's own review of the step clears the call. A call the review does not clear asks, and its card says why.**

- **The rule changed in one place.** `approval.Call` has `Cleared`, and `approval.Decide` lets a changing tool run after outside content when the policy is `always` and the call is cleared, with a standing approval for that call alone. Under `ask`, the default, a policy that does not read, or `never`, cleared changes nothing. A call that reaches other people asks whatever is cleared, and so does a call that carries an address the agent wrote.
- **The review is one more call to the turn's own model.** It is given the person's own messages of the chat and the step's calls, each by tool name and input. It is never given a tool's result, the assistant's text, a connector's description, or anything else the chat read.
- **It fails closed.** Only an explicit `"follows": true` for a call, in an answer of the one shape asked for, clears that call. A timeout, an error, a refusal, the spend cap, an answer that does not read, a call left out: each asks.
- **Only a turn the person sent themselves is reviewed.** A sub-agent's turn, a background task's, a schedule's, a research run's and a wiki job's ask as before.
- **A card can be answered Always**, on the cards that could be answered for the task. The call runs and the tools the card named are set to `always` for the person, in every chat, through the code the policy route uses.
- **`agents.step_review` has two values**, `review` (shipped) and `ask`. There is deliberately none that lets an Always tool run after outside content with no review.

[step-review.md](../step-review.md) has all of it.

## Why

- **It is what he asked for**, and it keeps the two halves of fixed rule 2 as written. The side effect happens under the approval policy: the person's own `always` for that tool. Content the agent read never grants approval: the review is given none of it, and what it judges by is the person's own words.
- **The person's Always is the grant, and the review is the net.** Without the person's `always` nothing changed. The review can only narrow what their policy already allows in a chat that read nothing from outside.
- **The turn's own model** is already allowed to read the chat (fixed rule 3) and already behind the person's spend cap. A second, fixed judge model would be a setting that sends a person's words somewhere they did not pick.
- **Recorded like any model call** (fixed rule 4), so what the review was sent and what it answered can be read afterwards for any step.
- **Always in every chat is the remembered answer he asked for.** It is his own answer on a card Keystone drew, through a route only his session calls. No tool sets a policy.

## What it costs

- **The rule is weaker than it was.** Before, after outside content, nothing ran without the person's own answer to that call or their leave. Now a call can run on a model's judgement. Decisions 0220 and 0221 said "every tool that changes something asks"; this record amends them, and the plan's sentences that describe how rule 2 is held are amended with it.
- **The review judges a call by its name and its input.** A browser connector's click by an element reference tells it nothing of what the click does. A judge that clears such a call has proved nothing, and a careful one will keep asking for them, so a browser errand may still be cards.
- **The judge is a model.** It can be wrong. It can be talked round by text inside a call's input, which the agent may have copied from a page; the instruction says to treat such text as data and as a reason for doubt, and that lowers the risk without removing it.
- **The instruction is the person's own setting.** A person can weaken their own review by rewriting it. It is theirs to weaken, as their policies are; no model can change a setting.
- **One more model call for each such step**, with its time and its cost, on the turn's own model.
- **A small local model** may not answer in the shape asked for. Then nothing is cleared and each step asks, as before.

## Weighed and not chosen

- **Always after outside content with no review.** One planted sentence in a page would then run any tool the person had ever set to always. The owner asked for a net, and the setting has no value for this.
- **Giving the review what the chat read**, so it could spot a planted instruction. Then content the agent read would be in front of the judge that grants, which is what rule 2's second half forbids.
- **A review of every turn**, sub-agents and unattended runs too. Their "user" message is written by a model or a job, so a review against it would be a model clearing a model. They ask as before until there is a way to carry the person's own words to them.
- **A fixed judge model, apart from the chat's.** It would need its own key, its own allowance under rule 3 and its own spend, and a person with one local model would have none.
- **Clearing on a looser answer**, such as the word "yes" anywhere in the reply. A call's input is echoed in the request, so a loose reader could be handed its verdict by the text it was judging.
- **Sending a long input cut short.** The judge would be clearing a different call from the one that runs.
- **A standing leave for a connector, with no end** (weighed in 1050). This is that, with the review as what makes it more than a switch.

## Amends

- **0220**: an approval is still a value only `internal/tools/approval` makes, and still covers one call. `Decide` now makes one a third way, for `always` after outside content when the call is cleared.
- **0221**: the mark is still on the chat. What it means changed for one row: a marked chat makes an Always tool's step go to the review, and asks when the review does not clear it.
