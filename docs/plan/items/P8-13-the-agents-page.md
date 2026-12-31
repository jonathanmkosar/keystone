# P8-13. The Agents page

Status: done
Lane: interface, agents
Depends on: P8-01, P8-02
Owner gate: none
Scope: Asked for by the owner on December 31, 2026. The side menu's Agents row opened a page that said it was not built. It lists background tasks, scheduled runs and sub-agents in every chat: what waits for the person, what is at work with Stop, and what has ended.
Proof: `go test ./internal/subagents`, `web/app/test/agentsRules.test.ts`.

See `docs/architecture/jobs.md`, "The Agents page".

## Built, December 31, 2026 (core 047)
