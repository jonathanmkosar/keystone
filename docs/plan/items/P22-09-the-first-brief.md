# P22-09. The first brief, by code alone

Status: done
Lane: agents
Depends on: P22-04, P22-07, P22-08
Owner gate: None.
Built without the gate: Everything.
Scope: `internal/brief`: the calendar, what is due, and what waits for a yes, written at `brief.time` with no model; the page Today, its buttons, a card on the new chat screen, and one notice.
Proof: `go test ./internal/brief ./internal/connectors ./internal/notify`: once at its time and late the same day; none when off, paused or without the view; an empty one makes no sound; a calendar that fails is a problem and the brief still comes; what is pressed changes the list and later briefs; the notice holds none of its words.

See `docs/plan/SPEC-version-five.md`, sections 1d to 1j, for what this item answers, and `docs/plan/PARALLEL.md` for lanes and gates.

## Built, December 30, 2026 (agents 066, decision 1111)
