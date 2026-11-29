# 0922. A proposal is a card task with no verdict, kept in research_proposals, and offered only where someone can answer it

November 29, 2026 · decided in P8-08

## The question

P8-07 keeps what was offered on `router_verdicts` and on the task's card columns, whose `card_offer` has a check of `''`, `card` or `action`. A proposal has no verdict, and has things of its own: the call and the agent's reason. Where is it kept, how does the screen find it, and where may the tool be offered at all?

## The decision

- **The task is P8-07's card task**, made by `Runner.Start` with a card of offer `card`, turn the proposing turn, and no verdict or probability. No column of P8-07's changes, and no table is rebuilt.
- **A table of its own, `research_proposals`** (owned by `internal/research`): the task, the chat, the turn, the call and the reason, unique by turn and call, going with its task. The turn runner reads it in one query, to know a retry of a proposed card's message.
- **The card's why** is "Proposed by the agent in the middle of its reply: <reason>", read from the table for a card task with no verdict.
- **`GET chats/{id}/research` lists proposals among `offers`**, first, each with `offer` card, `proposed: true`, the turn, the task, the answer read from the task's card, and the turn's messages. First, so that a turn whose verdict offered "Research this instead" and whose agent then proposed research is drawn with the proposal.
- **The tool is offered only where someone can answer the card**: the research runner is bound, and its `MayOffer` says yes, so never in a research task's own chat (its plan and report) and never in an unattended run's turn (a sub-agent's, a research part's, a background task's, a schedule's). The turn finds the proposer on the P8-07 hook by a type assertion (`turn.ResearchProposer`), so P8-07's interface is unchanged. A server with no research runner registers no tool.
- **`research.suggest` does not touch it.** As the spec says, with suggestions off the agent may still propose; a person who wants no proposals sets the tool to never.

## Why

- **Added lines only in the shared research files** (P8-09 builds on the same card code at the same time): a new file, a new table, a few added lines in `withCard` and the list.
- **The table is the agent's record** beside the verdict's, so proposals can be counted and measured like suggestions: how often the agent proposed, and what the person answered.
- **No one can answer a card in unattended work**, and a task starts no other (decision 0295).

## What it costs

- A second query for the why of a card task with no verdict, and one for the list.
- If the row could not be written, the card still works but its why is the general one and it is not listed as an offer; the turn's message stands in for it. This is logged.
