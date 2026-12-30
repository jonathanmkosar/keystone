# P22-11. The quick pass

Status: provisional
Lane: agents
Depends on: P22-01, P22-03, P22-06, P22-07, P22-10
Owner gate: Gmail connected, and the sorting trial run against the owner's own model (`tools/cases -live`).
Built without the gate: Everything, against the stand-in Google and a model that answers what a test says.
Scope: `internal/signals/sort.go` and `check.go`: each thing in the inbox is filed, put in the next brief, or raised today; by code where code can say, otherwise by a local or trusted model whose answer code checks against the message. Promises go to State and facts to the ledger.
Proof: `go test ./internal/signals ./internal/knowledge/facts`: rules, the checks, a reply, a model that is off, an answer that never reads, giving way, the calendar.

See `docs/plan/SPEC-version-five.md`, section 1c, for what this item answers, and `docs/plan/PARALLEL.md` for lanes and gates.

## Built, December 30, 2026 (agents 069, decision 1114)
