# P22-12. The check on real mail

Status: provisional
Lane: interface
Depends on: P22-11
Owner gate: Gmail connected, and he marks fifty messages.
Built without the gate: The page and its count, against invented mail.
Scope: `internal/signals/marks.go` and "Check the sorting" on the Today page: the person's newest fifty sorted messages, each marked right or where it should have gone, held to the bar of the sorting trial. Beside it, how the last fourteen days' briefs were used, which is what P22-16 counts.
Proof: `go test ./internal/brief ./internal/signals` and `npm test` in `web/app`.

See `docs/plan/SPEC-version-five.md`, section 1a, for what this item answers, and `docs/plan/PARALLEL.md` for lanes and gates.

## Built, December 30, 2026 (agents 071, decision 1116)
