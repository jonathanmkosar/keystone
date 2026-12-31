# P27-01. What went wrong, and its fix

Status: provisional
Lane: agents, interface (and the iPhone app's repo)
Depends on: P23-02
Owner gate: his use of it for some days
Scope: `internal/fixes`: what a person says was not right, takes back or declines, loops and failing tools are noticed; a private model finds the cause; a fact is corrected in his words, a skill or setting waits for his yes after a trial, and each fix keeps a case that is tried again. The Skills page's Fixes tab, and Not right under a reply.
Proof: `go test ./internal/fixes ./internal/turn -run 'Fix|NotRight|GoesWrong|PutRight|WaitsForAYes'`, `web/app/test/fixesWords.test.ts`.

See `docs/plan/SPEC-version-five.md`, step 6, and `docs/architecture/fixes.md`.

## Built, December 30, 2026 (agents 077, decision 1122)
