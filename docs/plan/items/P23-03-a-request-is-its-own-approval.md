# P23-03. A request is its own approval

Status: provisional
Lane: agents, interface (and the iPhone app's repo)
Depends on: P23-01, P23-02
Owner gate: his try: one change on his own calendar and one mail to somebody he names. The errand on his own account (spec, step 2) needs a browser connector as well.
Scope: a call the person asked for runs with no card, when the review ties it to their words and code finds everyone it reaches in them. Money asks every time. The trial of twenty requests, the drill's three cases, the "On request" choice on Approvals.
Proof: `go run ./tools/cases -requests`, `go test ./internal/tools/... ./internal/turn ./internal/trickdrill`, and the check `mandate`.

See `docs/plan/SPEC-version-five.md`, step 2, and `docs/architecture/mandate.md`.

## Built, December 30, 2026 (agents 075, decision 1121)
