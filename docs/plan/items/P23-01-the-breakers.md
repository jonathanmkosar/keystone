# P23-01. The breakers

Status: done
Lane: agents
Depends on: P22-08
Owner gate: none
Scope: `internal/turn/breaker.go`: a run that makes the same call with the same result, that fails the same way, or whose calls are refused step after step, is told to stop and ask. One that goes on is ended. A loop goes on the problems list.
Proof: `go test ./internal/turn -run 'Breaker|Circles|Told'`.

See `docs/plan/SPEC-version-five.md`, step 2.

## Built, December 30, 2026 (agents 073, decision 1119)
