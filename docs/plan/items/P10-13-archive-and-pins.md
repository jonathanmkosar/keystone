# P10-13. Archived chats and pinned projects

Status: done
Lane: chats
Depends on: P4-02
Owner gate: None. The owner's look at the side menu and Recents screens built on it (P10-14).
Built without the gate: Everything.
Scope: The server side of the spec's contract: a chat's `archived` flag, its PATCH and list filter, the manage table's `archived` filter, unarchive on a new message, a project's `pinned` flag and its PATCH, audit rows, the migration, the API description regenerated, `web/app/src/archiveCalls.ts` exactly as the spec gives it, and verify cases that an archived chat stays out of the default list and the default manage table.
Proof: Go tests for each rule of the contract; a web test of `archiveCalls.ts` against a stubbed fetch; verify green.

See `docs/plan/SPEC-menus-and-settings.md` for the gap list and the shared contract, `docs/plan/PLAN.md` for the intent, and `docs/plan/PARALLEL.md` for lanes and gates. The owner's screenshots are reference for layout and behaviour only; Keystone keeps its own look (`design/README.md`).

## Plan and result

### Plan (chats lane, November 29, 2026)

Branch `chats/p10-13-archive-and-pins-b`, cut from `reboot` at 11f41d1. A first attempt was stopped by accident with uncommitted work; its sound parts (the chat flag, the list filter, the table filter, the unarchive in `Append`, the migration and a chat test) were taken over and finished here.

- **The chat.** `chats.archived` (migration `20261129T140000_archive_and_pins.sql`); `chat.Archive`; `chat.Filter.Archived` (`ArchivedToo`, the zero value, `ArchivedLeftOut`, `ArchivedOnly`); `Append` clears the flag as it moves the chat to the top.
- **The routes.** `PATCH /chats/{id}` takes `archived`; `GET /chats` leaves archived chats out, `?archived=only` lists only them; the table's `archived` filter shows only them and without it they are out of rows, total, ids and search; `manageCalls.ts` lists the filter.
- **The project.** `projects.pinned` with a check that an archived project is never pinned; `Change.Pinned`; archiving unpins; a pin of an archived project is 400 with a sentence; `PATCH /projects/{id}` takes `pinned`.
- **Audit.** Each change is a call the shell already records, as starring is; tests read the entries back.
- **The screens' file.** `web/app/src/archiveCalls.ts`, byte for byte the spec's, and a test of it against a stubbed fetch.
- **Proof.** Go tests in `internal/chat`, `internal/projects` and `internal/turn`; the eighth part of the `manage chats` check in `verify`; the API description regenerated.

### Result (November 29, 2026)

Built as planned; nothing gated. `docs/architecture/chat.md` ("Archived chats"), `docs/architecture/projects.md` ("Pinned projects") and `docs/architecture/manage-chats.md` describe it; decisions 0960 to 0964 say why; the journal entry is `docs/journal/2026-11-29-chats-016.md`.

- `GET /api/v1/chats?archived=` takes only `only`; any other value is 400 (decision 0960).
- A new message from any writer, a reply or a scheduled run's included, brings a chat back (decision 0961).
- `{"archived": false, "pinned": true}` on an archived project brings it back pinned; `{"archived": true, "pinned": true}` is refused (decision 0963).
- A pin alone does not change a project's `changed`, so it does not reorder the list (decision 0964).
- `web/dist/` is unchanged by this item: nothing on screen imports the new file yet, and the build came out the same.

Questions for the owner, each built to the recommended answer:

1. Should a project's page list its archived chats? Built: yes, each marked `archived`, since the page is the project's whole record. Recommended: keep it so; the project screen can draw them apart later.
2. Should a scheduled run's message bring its archived chat back? Built: yes, as any message does (the contract ties the return to the move to the top). Recommended: keep it so; turning the schedule off is the way to silence it.
