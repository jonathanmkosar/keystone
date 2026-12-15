# P7-10. Default connectors for everyone or one person

Status: provisional
Lane: agents + interface
Depends on: P7-06
Owner gate: Approval of the settings mockups (P1-07), for the screens only.
Built without the gate: The server side in full; the screens from the drafts, provisional.
Scope: The admin's connectors with `for` (everyone or one person) in `data/admin/` and their tokens in the install vault; `connectors.general_off`; `tools/admin connector add` for command connectors; a chat offered three groups; reserved names; the pool keyed by person and connector; install-wide limits on an admin connector, using P7-06's states and soft tests generalized to any shared service, with a reserve. Screens: a person's Connectors and Operations rows; the admin's Connectors (general and for a person) and Operations rows. Uses the admin account's storage from P15-01's rework.
Proof: Every Part 1 line of the spec's proof.

See `docs/plan/SPEC-connectors-and-weather.md`, Part 1, for the design this item delivers; `docs/plan/PLAN.md` for the intent; and `docs/plan/PARALLEL.md` for lanes and gates.

## Plan

Branch `agents/p7-10-default-connectors`, cut from `reboot`.

**New packages, so the admin side reaches none of a person's content** (`tools/verify/adminisolation.go` forbids `internal/connectors`, `internal/mcp/` and `internal/tools/` to `adminview` and `adminapi`):

1. `internal/sharedservice`: P7-06's five states (`ready`, `cooling`, `out`, `failing`, `refused`) and its soft tests, generalized from search providers to any service the install shares, in new code (nothing in `internal/tools/web` changes). Limits a minute, an hour, a day and a month, counted for the whole install, with a reserve held back (`Rules.ReservePercent`). A `Ledger` keeps each service's state and counts in `data/admin/services.db`, and each person's calls a month. `Admit` lets a call through, refuses it with when the service is expected back, or lets one call through alone as a soft test; `Ticket.Done` says how it went. This is the seam P7-11's Open-Meteo counts use.
2. `internal/sharedconnectors`: the admin's connectors, in `data/admin/connectors.db`, each with `for` (`everyone` or a person's id), limits, enabled and outside marks, the tools it last listed, and its token in the install vault as `connector.<name>`. No route returns a token. The address rules are a person's (decision 0311), given by the caller as a function, so this package imports no network code.

**In `internal/connectors`** (new files where it can): a chat is offered the person's own connectors, then the admin's for them, then the general ones not in their `connectors.general_off`, each still switched per chat. An admin connector's tool runs for the person who called it (their audit log, through the tool loop as now), through the ledger (limits, states, the reserve, a soft test), with a session kept per person and connector (`tenant/shared:<name>` in the pool). A person's new connector cannot take an admin connector's name that is theirs (general or for them); an admin connector cannot take a name any person has. `GET /api/v1/connectors` gains `shared`: the admin's connectors the person gets, by name and state, with their tools and the person's calls this month; never a token, address or command. Policies (`Known`) include them.

**The admin side:** `adminview` gains a view of the admin's connectors (new file), with every change of a connector for one person written in that person's log before and after; `adminapi` gains `/api/v1/admin/default-connectors` (list, add a remote one, change, remove, check now), a path with no part named `connectors`, which the admin isolation check keeps for a person's routes. Switching a general connector off for one person is the existing person-settings route with `connectors.general_off`. Reaching a server to list its tools, and the names people use, are functions `internal/app` hands the view, so `adminapi` still imports no network or content package.

**`tools/admin connector add|list|remove|token|check`**: command connectors (stdio) from the command line only (decision 0310), any kind, with `for`.

**Settings:** `connectors.general_off` (tenant-admin); `connectors.reserve_percent`, `connectors.cooling_for`, `connectors.cooling_max`, `connectors.fail_after`, `connectors.fail_cooldown`, `connectors.test_first`, `connectors.test_max` (install, read at start, `restart`).

**Screens** (provisional on P1-07): Settings → Connectors lists the admin's connectors below the person's own, by name and state; Operations gains a Connectors section; the admin's Connectors screen (general, and for one person with the general ones switched off for them) and an Operations part with each admin connector's state, calls today and this month against its limits, and use for each person.

**Proof**, as tests on this machine: the three groups in order, a connector for one person never offered to another, a general one switched off never offered; no token in any reply, view, audit entry or file; a person cannot change or remove an admin connector, nor take its name; each call in the caller's audit log and the admin's counts with use per person; limits moving a connector through the states, soft tests one at a time with the wait doubling, the reserve holding; sessions per person; the routes and the command. Weather is P7-11's: it adds a `builtin` transport in `sharedconnectors` and counts Open-Meteo in the ledger.

## Result

Built on `agents/p7-10-default-connectors`; journal agents 020, decisions 0780 to 0786, [connectors.md](../../architecture/connectors.md) "The admin's connectors" and [shared-services.md](../../architecture/shared-services.md).

- The server side in full: `internal/sharedservice` (P7-06's states and soft tests generalized, limits a minute to a month for the whole install, a reserve, the ledger in `data/admin/services.db`), `internal/sharedconnectors` (the admin's connectors in `data/admin/connectors.db`, tokens in the install vault), the three groups in a chat, reserved names, a session per person and connector, `/api/v1/admin/default-connectors`, `tools/admin connector`, `connectors.general_off` and seven `connectors.*` install settings.
- Every Part 1 line of the spec's proof passes, on servers on this machine (`internal/sharedservice`, `internal/connectors`, `internal/turn`, `internal/app`, `tools/admin`, and a `no keys in output` surface).
- The screens (a person's Connectors and Operations rows; the admin's Connectors, general and for a person, and Install rows) are drawn from the drafts and tokens, seen in a browser against a server from this branch, and are provisional on the settings mockups (P1-07).
- Weather (P7-11) builds on it: a `builtin` transport in `sharedconnectors`, and Open-Meteo counted with `sharedservice`.
