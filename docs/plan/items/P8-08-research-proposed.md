# P8-08. Research proposed in the middle of a reply

Status: done
Lane: agents
Depends on: P8-07
Owner gate: None.
Built without the gate: Everything.
Scope: The `propose_research` tool, always asking, ending the step with the card; the standing instruction that tells the agent when to propose.
Proof: `propose_research` shows the card and ends the step, and is never run without asking.

See `docs/plan/SPEC-research-suggested.md`, "Proposed in the middle of a reply", for the design this item delivers; `docs/plan/PLAN.md` for the intent; and `docs/plan/PARALLEL.md` for lanes and gates.

## Plan

Branch `agents/p8-08-research-proposed`, cut from `reboot` at f4276f4.

**The tool (`internal/turn/proposeresearch.go`, new).** `propose_research`, input `question` and `reason`, registered beside `get_location` when the server has a research runner. It changes something (it is not read-only) and is Keystone's own (`Inside`). The registry never runs it: no approval is ever made for it, so `tools.Run` refuses it, and the turn answers its call with `Decline`, which the audit log records like any call.

**Always asks.** In `approveStep`, a call of `propose_research` goes to `approval.Decide` with the policy `ask` whatever the person set, unless they set `never` (then it is not offered and a call is refused). Its asking is the research card, not an approval card: once the step's other calls are answered, the turn asks the research runner, through the P8-07 hook, for a card of its own (`Propose`, found on the hook by a type assertion, so P8-07's interface is unchanged), answers the call with Keystone's words, writes the card's message as its reply and ends the turn with no further model call. Setting `always` for it is refused by the policy route, since there is nothing for always to allow. `approval.Decide`, `Check`, `CheckCall` and the fixed rules check are unchanged.

**Where it is offered.** Only where the person can answer the card: the hook is bound and `MayOffer` says yes (not a research task's own chat, not an unattended run's turn). Not in a Just answer turn: a retry of a proposed card's message refuses it, and the model is told to answer from what it has. A card that cannot be made (too many tasks under way) is said to the model, and the turn goes on.

**The card (`internal/research/propose.go`, new).** An ordinary card task (`Runner.Start` with a card), offered in place of the reply (`card_offer = card`), with no verdict. A new table, `research_proposals`, keeps the task, its chat, turn, call, the agent's reason and the card's message. The card's `why` says the agent proposed it and why; `GET chats/{id}/research` lists proposals among `offers` (first, `proposed: true`). The answers, the routes and Just answer (a retry of the card's message, a branch beside it) are P8-07's. Added lines only in `card.go` (`withCard`) and `routes.go` (`list`); one added field on `turn.ResearchOffered`.

**The standing instruction.** `agents.propose_research_text` (tenant), added to the standing instructions of a call that offers `propose_research`, right after `agents.ask_when_unsure_text` (`withProposing`, beside `withAsking`), and in the load test's fast path the same way. Empty sends none.

**The screen.** A reply with a proposal is drawn as it is (its steps and words), with the card in place of the card's message.

**Proof.** `go test ./internal/research` on the real server, the turn runner and a scripted fake model: a call of `propose_research` shows the card with a real plan and ends the step (no further model call); with the policy set to always it still only shows the card; nothing beyond the plan starts before an answer; Start research starts it; Just answer answers as a branch and does not propose again; never: not offered and refused; a task's own chat is not offered it; `tools.Run` refuses it with no approval. `go test ./internal/turn` for the instruction. `verify` green.

## Result

Built on `agents/p8-08-research-proposed`; journal `docs/journal/2026-11-29-agents-027.md`, decisions 0920 to 0923, contract in `docs/architecture/research-mode.md` ("Proposed in the middle of a reply").

- `propose_research` (input `question`, `reason`) always asks, whatever the policy, and its asking is P8-07's research card: no approval card, the card's plan made first, the step ending with the card's message and no further model call, and nothing more of research starting without the person's answer. The policy route refuses `always`; `never` leaves it out. The registry never runs it. `approval.Decide`, `Check`, `CheckCall` and the fixed rules check are unchanged.
- Offered only where someone can answer the card: not in a research task's own chat, not in an unattended run. Just answer goes on from the tool's answer as a branch, and that turn proposes no more research.
- The standing instruction is `agents.propose_research_text`, a paragraph right after `agents.ask_when_unsure_text` in a call that offers the tool, and in the load test's fast path the same way.
- `research_proposals` keeps the agent's reason, shown as the card's why; `GET chats/{id}/research` lists proposals first among `offers`, `proposed: true`. On the screen the reply keeps its steps and words, with the card in place of the card's message.
- The proof passes on the fake provider (`internal/research/propose_test.go`, scripted and recorded, `fixtures/test-tenant/turns/research-proposed.json`) and was seen in a browser on the recorded turns, Just answer included. The item has no owner gate, so it is done; the card's own look stays provisional under P8-07 (P1-05).
