# P15-05. The admin isolation drill

Status: done
Lane: core
Depends on: P15-02, P15-03, P15-04, P15-06
Owner gate: None.
Built without the gate: Everything.
Scope: The second part of the `admin isolation` check: marker words in a second person's chats, titles, files, memory, traces and audit log, then every admin route called, and the server's log read. A standing check in `verify`.
Proof: No marker word appears in any admin route's reply or in the server's log. The check fails if one does.

See `docs/plan/SPEC-router-and-admin.md`, Part 2, "Reading another person", for the design this item delivers; `docs/plan/PLAN.md` for the intent; and `docs/plan/PARALLEL.md` for lanes and gates.

## Plan

Branch `core/p15-05-admin-isolation`, cut from `core/p15-04-views` on December 20, 2026. The first part of the check (imports, the two doors, both logs) stays as it is. The second part is a drill on the rig of the tenant isolation drill (`internal/isolationdrill`), which already fills a person, through the real server, with marked content of every kind.

- `internal/isolationdrill/admin.go` (new), `RunAdmin`: the rig's first person, then what the tenant drill does not mark, since its second person may guess it: the titles (chat, artifact, project, style, schedule, task, file names); a trace, a search, and the audit log's copies of them; and things that go wrong with the person's words in them: a model that fails and repeats the message, a memory pass whose answer does not read, a connector's tool that fails. The person also uses a connector the admin shares, since what a person's calls leave on the admin's own things is a way to the admin.
- The drill first proves its premise: each place the spec names (chats, titles, files, memory, traces, audit log) does hold a mark.
- An admin account, made by the caller as the command line makes one, signs in and calls every admin route with real values: the person's id, their ids in place of an admin's own, a wrong body. A route the drill has no call for fails it, so a new admin route cannot go untried. The admin also asks every route of the person's with the person's real ids.
- No mark, and no id of the person's chats or files, is in a reply's body or headers. No mark is in a line of the server's log, from its start to its stop, the standard library's log included.
- `tools/verify`: the drill as the last part of `admin isolation`.

A leak it finds is fixed where it leaks. Proof: the drill's own test plants a mark in a reply and in the log and wants both found; and each kind of failure is tried by hand once, by making the server leak, and written in the journal.

## Result

Built on December 20, 2026 on `core/p15-05-admin-isolation`. `docs/architecture/admin.md` describes it; decisions 1058 and 1059; journal core 038.

- The drill is the last part of `admin isolation`: 311 tries. No mark is in a reply of any admin route.
- It found a real leak in the server's log: five lines printed a provider's message, which may quote the person. The log now cuts those words out of every line (decision 1058).
- The check was seen to fail, with a title planted in the admin's list of people and a message planted in a line of the log.

Left: the passkey routes are called and refused, since passkeys are off as shipped. Names of connectors, secrets and models are in the log's paths.
