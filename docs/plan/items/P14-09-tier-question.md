# P14-09. Auto asks the measured tier question

Status: provisional (models), on the owner's live check: his decision model answering the tier question through Keystone, with his ladder and his tier steps. Everything else in the proof passes on hand-written exchanges, the fake provider and the test tenant's recorded verdicts (journal models 013).
Lane: models
Depends on: P14-02, P14-03
Owner gate: His decision model (`d3:4b` on Ollama, the one he measured) registered as the decision model, and his ladder; his tier steps if the spread over the ladder is not what he wants.
Built without the gate: Everything: the score question on the seam, the adapter and the fake; the tier verdict, its settings and its rule; the cut.
Scope: The owner measured a question on his decision model: a score over four tiers of model, on the task's text alone, 85% exact on 120 tasks and never a cloud task kept local. Auto asks it in place of P14-03's choice among the steps. A `score` question in `internal/seam` (levels numbered from 0, a probability for each, the endpoint's score), in the systemone adapter's wire and in the fake provider. A setting `router.verdict_question`, `tiers` (the default) or `steps` (P14-03's question, unchanged). The measured wording as settings. The measured rule, with `router.tier_quantile`, in place of `router.min_confidence` in `tiers` mode. `router.tier_steps`, or the tiers spread over the ladder; a tier whose step is no candidate moves up, or down to the highest. The head-and-tail cut. The timeout and the late or failed verdict are unchanged (decision 0671).
Proof: Tests for the score's wire and checks, the tier rule with its quantile edge cases, the cut, the tier-to-step mapping with candidates missing, and both modes in the router. A held chat never gets a hosted step, whatever tier the verdict is sure of, in both modes (the `sensitive content` check). `verify` is green.

See `docs/plan/SPEC-router-and-admin.md`, Part 1, "The verdict", for the design this item changes; `docs/architecture/router.md`, "The tier question", for what was built; `docs/plan/PLAN.md` for the intent; and `docs/plan/PARALLEL.md` for lanes and gates.

## Plan

Branch `models/p14-09-tier-question`, cut from `reboot`.

1. `seam.QuestionScore`: levels as options with ids `0` to n−1, each described; `DecisionAnswer.Score`; the request and result checks; `seam.LevelIDs`.
2. The systemone wire: `criteria` as an ordered list, the answer's `probabilities` and `score` read, its `legend` and `confidence` not kept. A hand-written exchange with the measured wording in `fixtures/systemone/exchanges.json`; malformed scores refused.
3. The fake: a tier script in `fixtures/fake-provider/decisions.json`; the test tenant's recorded verdicts and the other lanes' inline scripts answer `tier` beside `step`, so one recording serves either mode.
4. `internal/router/tier.go`: the tier question, `TierOf`, the tier's step and candidate, the cut. `verdict.go` asks it in `tiers` mode; `router.go` reads it. Eleven settings in `settings/models.json`.
5. `tools/verify/router.go`: the `sensitive content` case run in both modes, with every tier and with tier steps naming hosted steps.
6. Docs, decision 0997, journal models 013, STATE.

## Status

Provisional on the owner's live check. Built and proven offline on December 1, 2026 (journal models 013).
