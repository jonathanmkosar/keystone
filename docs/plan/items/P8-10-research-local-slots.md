# P8-10. Research and the local machine

Status: provisional
Lane: models
Depends on: P14-06
Owner gate: The owner's assumed answer on local slots.
Built without the gate: Everything, provisional on that answer.
Scope: `research.local_slots`: research calls to local models counted for the person at once; a part past the limit goes to the next step of the ladder, as when the local machine is down, and never waits.
Proof: With one slot, a second local call of a research task goes to the next step and never waits, and live chat on the local model is answered while research runs.

See `docs/plan/SPEC-research-suggested.md`, "The local machine", for the design this item delivers; `docs/plan/PLAN.md` for the intent; and `docs/plan/PARALLEL.md` for lanes and gates.

## Plan

Built to the recommended answer in `docs/briefs/research-suggested.md` (one local slot), provisional on the owner's.

**What is counted.** A research turn on Auto: a turn of a research task's own chat (its plan and its report) or of one of its parts' chats. Since P14-06 each of those turns is routed by the router before its first call, and the turn holds its step for every tool step, so a slot is held for the whole turn, from its routing to its end, not for each call. A live chat's turn is never counted and never reads the counter.

**Where the counter lives** (a decision record): in memory, in the turn runner, one count per person (tenant), across every research task the person has. Nothing in the record: a restart ends every turn that held a slot, so nothing is lost.

**How a turn takes a slot.** Before the router is asked, a research turn tries to take one of `research.local_slots`:

- One is free: it is taken, and the turn is routed as before. When the router chooses a step that is not local, or the message is routed again because the local machine did not answer, the slot is given back at once. Otherwise it is given back when the turn ends, however it ends.
- None is free: the turn is routed with a new fact, `Facts.LocalBusy`. The router skips the local steps as it does for a down machine (`local_busy`), does not ask a local decision model (rules only, `local_busy`), and the reply carries the notice `local_busy`. It never waits.
- No other step may take it (a held chat whose only steps are local, or a ladder of local steps only): the turn is refused with `local_busy`, retryable, as a down machine refuses with `local_unavailable`. The research report says which part did not finish.

Reserving the slot before the verdict means a research verdict asked of a local decision model also stays inside the slots.

**Not counted:** research off Auto (no ladder, so no next step: it uses the model named, as before), a research turn going on after an approval (its step was chosen before and cannot move), and "Try a stronger model" asked by the person. Each is written down in the component doc.

**The setting:** `research.local_slots`, int, 1, install, in `settings/models.json`, read at every research turn (no restart). Zero sends no research to a local step; a value below zero counts as zero.

**Code** (new files where possible):

- `internal/router/busy.go` (new): `SkipLocalBusy`, `CodeLocalBusy`, `NoticeLocalBusy`, `OnlyLocalBusy`. Lines added to `rules.go` (`Facts.LocalBusy`, the skip, the refusal) and `router.go` (the notice, the local decision model), and one reason line in `verdict.go`.
- `internal/turn/researchslots.go` (new): the counter and its use. Lines added to `config.go` (`Options.ResearchChat`) and `auto.go` (take before routing, give back after) and `runner.go` (give back when the turn ends).
- `internal/research/localslots.go` (new): `research.InResearch(ctx, store, chatID)`, a task's own chat or one of its parts' chats. One line in `internal/app/app.go` wires it.
- The web's words for the notice and the rules-only reason, if `verify` allows `web/dist` to be left to the integrator.

**Proof** (`go test`, the fake provider, the test tenant's recorded ladder, nothing off this machine):

- The router: a local step skipped as `local_busy`, its notice, a local decision model not asked, the refusal `local_busy`, a down machine taking precedence, a held chat never moved to a hosted step by it.
- The counter: take, give back, the limit per person, two people apart, zero and below.
- The turn: with one slot, a research turn holding a local step, a second research turn routed while it runs goes to the next step at once, with the notice, and never waits; a live chat's turn on the local step is answered while the research turn still holds its slot; the slot is given back when the turn ends, and when the step chosen is not local.

**Write-up:** `research-mode.md` and `router.md`, decisions from 0840, journal models 012.

## Result

Provisional on the owner's answer on local slots (STATE's "Research follow-ups and the local machine" row), built to the recommended one slot. Journal models 012; decisions 0840 to 0842; `docs/architecture/research-mode.md`, "The local machine", and `router.md`.

- `research.local_slots` (int, 1, install) in `settings/models.json`, read at every research turn.
- The turn runner counts, in memory, for each person and across tasks, the research turns on Auto that hold a slot (`internal/turn/researchslots.go`). A slot is taken before the router is asked and held for the whole turn on a local step; it is given back at once when the step chosen is not local or the message is routed again, and otherwise when the turn ends.
- With every slot taken, the router is given `Facts.LocalBusy`: local steps are skipped (`local_busy`), a local decision model is not asked, and the reply carries the notice `local_busy`; with no other step the turn ends at once with `local_busy`, retryable. It never waits. A down machine is said first.
- `research.InResearch` says which chats are research's (a task's own and its parts'); `internal/app` gives it to the turn runner as `Options.ResearchChat`. Live chat is never counted.
- Proof: `go test ./internal/turn` (`TestResearchUsesOneLocalSlotAndLiveChatIsNeverHeld` and three more), `./internal/router` (`busy_test.go`), `./internal/research` (`TestInResearch`). No case in `verify`.
- Not counted: research off Auto, a turn going on after an approval, "Try a stronger model", the fallback chain's local model at the cap. The web's words for `local_busy` are in the source; `web/dist` was not rebuilt.
