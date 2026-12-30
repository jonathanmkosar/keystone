# P22-14. What was left out, turning down, and today's notices

Status: provisional
Lane: agents
Depends on: P22-13
Owner gate: Gmail connected, for mail to leave out; a phone that gets notices.
Built without the gate: Everything, against invented mail.
Scope: `internal/signals/left.go`, `internal/brief` and the Today page: the mail that is in no brief, with "Should have been here"; "Not again" for a conversation, a sender or a kind of line; a sender dismissed again and again turned down, with one press to undo; a notice for what needs the person today.
Proof: `go test ./internal/brief ./internal/notify`, `npm test` in `web/app`, and `go run ./tools/verify`.

See `docs/plan/SPEC-version-five.md`, sections 1f and 1g, for what this item answers, and `docs/plan/PARALLEL.md` for lanes and gates.

## Built, December 30, 2026 (agents 070, decision 1115)
