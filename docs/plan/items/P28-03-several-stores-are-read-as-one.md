# P28-03. Several stores are read as one

Status: provisional
Lane: knowledge, interface (and the iPhone app's repo)
Depends on: P6-06, P28-01
Owner gate: he has something in two stores, and a chat finds both
Scope: A person writes to one knowledge store, and chats read every store they hold something in.
Proof: `go test ./internal/knowledge/recall -run Store`, `go test ./internal/turn -run 'OtherStore|EveryStore'`, `web/app/test/memoryPages.test.ts`.

See `docs/plan/SPEC-version-five.md`, "memory as a plug-in", part 3, and `docs/architecture/knowledge.md`.

## Built, December 30, 2026 (knowledge 028, decision 1125)

Recall, the lookups, the picture of the person, a page of another store on the Memory screen, forgetting where a fact is kept, the switch, and the line on the web that says what else is read. The iPhone's follows in its repo.
