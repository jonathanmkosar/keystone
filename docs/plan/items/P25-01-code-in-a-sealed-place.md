# P25-01. Code it writes runs sealed off

Status: provisional
Lane: agents, interface (and the iPhone app's repo)
Depends on: P7-01, P9-03
Owner gate: his use of it for some days
Scope: `internal/sandbox` and the `run_code` tool. Code a model wrote runs in an engine with no files and no network, in a process of its own, and reaches only the files and the reading tools its call names, each call by the person's own rules.
Proof: `go test ./internal/sandbox`, `go test ./internal/turn -run CodeInATurn`, `web/app/test/codeStep.test.ts`.

See `docs/plan/SPEC-version-five.md`, step 4, and `docs/architecture/sandbox.md`.

## Built, December 30, 2026 (agents 078, decision 1123)

The research, the engine, the helper process, the tool, its calls through the gate, and the step that shows the code. Skills need nothing more: a skill's instructions may hold code, and the person approves them. Hooks stay rules and not code (decision 1097).
