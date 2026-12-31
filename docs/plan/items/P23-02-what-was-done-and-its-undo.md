# P23-02. What was done, and its undo

Status: provisional
Lane: agents, interface (and the iPhone app's repo)
Depends on: P23-01
Owner gate: his try on his own calendar
Scope: `internal/undo`: each thing an agent changed, kept by the tool that did it, with a way back that code runs. Google's calendar and drafts, scheduled tasks, skills and hooks. Under each reply, and on the Today page's Done tab.
Proof: `go test ./internal/turn ./internal/connectors ./internal/schedules -run 'WasDone|TakenBack'`, `web/app/test/doneWords.test.ts`.

See `docs/plan/SPEC-version-five.md`, step 2, and `docs/architecture/undo.md`.

## Built, December 30, 2026 (agents 074, decision 1120)
