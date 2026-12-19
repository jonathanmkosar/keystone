# P10-23. Leave for a task: one answer, then the agent does it

Status: provisional: waits on the owner's try in his own chat
Lane: agents
Depends on: P10-22
Owner gate: None to build, since December 19, 2026: his words "just does what I say" and "it should be more permissible" are taken as his yes to the recommendation below. His try: the errand, in a new chat.
Built without the gate: Parts 1 and 3. Part 2 is held.
Scope: The owner's ask of December 19, 2026: "Can we design such that the agent is not bothering me and just does what I say". A design in three parts, each of which can be built alone.
Proof: `go test ./internal/tools/approval ./internal/tools/leave`; `go test ./internal/turn -run TestOneAnswerForATaskLetsItsNamedToolsRun`: a task whose card the person allowed runs its named tool with no further card after the chat read a notice that told the agent to send a postcard, and the postcard still asks. The `approval` check in `verify` holds the leave's edges.

## Built, December 19, 2026 (agents 040, decision 1043)

- **Part 1, one card for a task.** `allow_task` and the leave: [task-leave.md](../../architecture/task-leave.md). The card names sites and tools, not kinds of action: a site and a tool can be checked, a kind the model names cannot.
- **Part 3, a tool that saves a key.** Built in P10-24 as `save_search_key`.
- **Part 2, sites he trusts always.** Not built, as recommended.

Not proven here: that his local model calls `allow_task` by itself. The standing words tell it to; the tests script the model.

## What asks today

| What | When it asks | Can he stop it asking today |
| --- | --- | --- |
| A tool that changes something | Unless he set it to Always on the Approvals screen | Yes, per tool |
| The same tool, after the chat read a web page, mail or a connector | Every time, whatever he set | No |
| A click or typing on a site he is signed in to | Every time | No |
| Sending to other people, or inviting them | Every time | No |
| Paying with a saved card | Every time | No |
| His location | Once, then "Allow for my account" | Yes |

Most chats read something from outside early, so the second and third rows are where the cards come from.

## The design

**1. One card for a task.** When he asks for something that needs side effects, the agent first says what it will do outside Keystone, as a short list: the sites, and the kinds of thing it will do on each (sign in, make a key, fill this form). He answers once: Go. Those sites and kinds are then allowed for that task, after outside content and on a signed-in site too. Anything off the list asks as it does today. The leave ends with the task.

This keeps fixed rule 2 as written: the approval is his own answer to a card Keystone drew, and nothing the agent read can add to the list. What changes is that one answer covers a named set of calls and not one call (decision 0220 would be amended).

**2. Sites he trusts the agent on.** Signed-in sites already has Ask first for each site. Add its opposite, for a site he names: clicks and typing there run without asking, except words that pay, buy, send, post or delete.

**3. A tool that saves a key.** `save_search_key`: the agent hands Keystone a key it read on a page, for a provider it names, and Keystone stores it in his vault. It asks once, with the provider and the last four characters. Only a local or trusted model is offered the tool, since the key passes through the model.

## What never stops asking

Paying, sending to other people, deleting, and anything a page asked for that he did not. A card for these is the point of the rule, not a bother to remove.

## The recommendation

Build 1 and 3. Hold 2 until 1 has been lived with: a standing leave on a site is the one of the three that a bad page could lean on.
