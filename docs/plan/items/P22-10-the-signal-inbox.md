# P22-10. The signal inbox

Status: provisional
Lane: agents
Depends on: P22-02, P22-08
Owner gate: Gmail connected, for the live check.
Built without the gate: Everything, against a stand-in Google.
Scope: `internal/signals`: what is new in a person's mail and calendar, asked for every two minutes and written down once in `watch.db`.
Proof: `go test ./internal/signals ./internal/google ./internal/connectors`: new mail, a sent reply, a moved, new and cancelled event, a marker that is too old, pages, Google down, the same message twice, and a stop halfway; each thing is in the inbox once and no message's own words are read.

See `docs/plan/SPEC-version-five.md`, section 1b, for what this item answers, and `docs/plan/PARALLEL.md` for lanes and gates.

## Built, December 30, 2026 (agents 068, decision 1112)

## What is left

The live check, once the owner's Google client is in: connect Gmail and look at the audit log for `gmail_whats_new`.
