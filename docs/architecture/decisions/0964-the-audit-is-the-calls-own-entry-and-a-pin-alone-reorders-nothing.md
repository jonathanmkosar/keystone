# 0964. The audit row is the call's own, and a pin alone reorders nothing

November 29, 2026 · decided in P10-13

## The question

The item asks for audit rows: "each change is written in the person's audit log, as starring is". Does archiving or pinning need an audit entry of its own kind? And a project's list is ordered by when it was changed: does a pin change that?

## The decision

- **No new kind of entry.** Starring is recorded by the shell: every call goes through `audit.Wrap`, which writes a `started` entry before the handler runs and an `ok`, `refused` or `error` entry after, with the method and the path. Archiving a chat (`PATCH /api/v1/chats/{id}`) and pinning a project (`PATCH /api/v1/projects/{id}`) are such calls, so they are recorded exactly as starring is, a refused pin included. The tests read the entries back.
- **A pin alone leaves `updated_at` as it was**, so pinning a project does not move it to the top of the projects list, as a star does not move a chat. A pin sent with another change moves the project as that change does. Archiving a chat changes nothing of its place by activity either.

## Why

- "As starring is" names the existing record. A second entry for the same call would say the same thing twice, and a new audit kind would be a change in shared code no other part needs.
- The order of the list is about the project's own content: its name, instructions, files and archive. Where it sits in the side menu is the person's arrangement, not a change to the project.

## What it costs

- The audit entry says the route, not the value: it shows that a chat was patched, not whether it was archived or brought back. That is true of starring and renaming too, and the request body is never written to the audit log, by design.
