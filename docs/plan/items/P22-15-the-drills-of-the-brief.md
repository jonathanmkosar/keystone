# P22-15. The drills: two people, a tricked email, all the cases

Status: done
Lane: agents
Depends on: P22-14
Owner gate: none
Scope: `internal/briefdrill`: the real server with two people and a mailbox each, every message of the sorting trial, and a model that does what a planted order says. The standing check `brief drill`.
Proof: `go test ./internal/briefdrill ./internal/signals ./internal/brief`, and `brief drill` in `go run ./tools/verify`.

See `docs/plan/SPEC-version-five.md`, the table of step 1, for where this item stands, and `docs/architecture/brief-drill.md` for what it holds.

## Built, December 30, 2026 (agents 072, decision 1117)
