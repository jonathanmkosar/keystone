# P10-13. Archived chats and pinned projects

Status: todo
Lane: chats
Depends on: P4-02
Owner gate: None. The owner's look at the side menu and Recents screens built on it (P10-14).
Built without the gate: Everything.
Scope: The server side of the spec's contract: a chat's `archived` flag, its PATCH and list filter, the manage table's `archived` filter, unarchive on a new message, a project's `pinned` flag and its PATCH, audit rows, the migration, the API description regenerated, `web/app/src/archiveCalls.ts` exactly as the spec gives it, and verify cases that an archived chat stays out of the default list and the default manage table.
Proof: Go tests for each rule of the contract; a web test of `archiveCalls.ts` against a stubbed fetch; verify green.

See `docs/plan/SPEC-menus-and-settings.md` for the gap list and the shared contract, `docs/plan/PLAN.md` for the intent, and `docs/plan/PARALLEL.md` for lanes and gates. The owner's screenshots are reference for layout and behaviour only; Keystone keeps its own look (`design/README.md`).
