# P7-08. Web search screens and monitoring

Status: provisional (the settings mockups, P1-07, for the screens)
Lane: agents + interface
Depends on: P7-06, P7-09, P15-02
Owner gate: Approval of the settings mockups (P1-07), for the screens only.
Built without the gate: The server side in full; the screens from the drafts, provisional.
Scope: Watching in Operations, changing in settings. Routes for a person's own providers, and for the admin's (general and for one person; keys written and never returned). A person's Settings → Web search (their own, and the admin's they get by name) and their Operations rows. The admin's Providers → Web search → General, A person → Web search, and the admin's Operations rows, each out or refused row linking to its settings. The step row naming a provider that was not the first tried.
Proof: A person manages only the providers they added and sees the admin's by name only. No route returns a key. Operations shows each provider's state, quota left and searches, and the admin's figures equal the audit log's counts.

See `docs/plan/SPEC-web-search.md`, "Records and screens", for the design this item delivers; `docs/plan/PLAN.md` for the intent; and `docs/plan/PARALLEL.md` for lanes and gates.

## Plan

Branch `agents/p7-08-search-screens`, cut from `origin/reboot` at f4276f4.

The contract first, then the screens on it.

- **A person's routes** (`internal/tools/web/routes.go`, new): `GET /api/v1/web-search` (their own providers with state, quota left, next reset or test and searches this month; the admin's they get by name only, from `web.Offered`; the kinds), `POST /api/v1/web-search/providers` (add, the key written to their vault), `PUT /api/v1/web-search/providers/{name}` (change, or a new key), `DELETE /api/v1/web-search/providers/{name}`, `PUT /api/v1/web-search/providers` (the order). A reply has no key and no key name, only whether a key is stored. A name of the admin's is 404 to a person: they change only what they added. `provider.tavily` is moved first, as a search does.
- **The admin's routes** (`internal/adminview/search.go` and `internal/adminapi/search.go`, new): `/api/v1/admin/web-search` (list, add, the order), `/api/v1/admin/web-search/{name}` (change, key, remove), `/api/v1/admin/web-search/use` (each person's search use: the admin's providers by person, and a person's own only as counts, read through the view so each person's log has the read). The admin side cannot import `internal/tools/web`, so `internal/app` hands the view the web package's functions over neutral types (`internal/app/search.go`, new), as P7-10 did. A change to a provider for one person is in their own log. A provider for a person who is gone is listed as such with only a remove button (the owner's answer in STATE). The strategy is `web.strategy` on the existing install settings route; switching a general provider off for one person is `web.general_off` on the existing person-settings route.
- **What the screens need from the package**: the next soft test (`View.TestDue`, `Offer.TestDue`), and the kinds with their titles.
- **Screens** (provisional on P1-07, drawn from the settings screens, Operations and the tokens): Settings → Web search (`WebSearchSettings.tsx`); a Web search section in Operations; the admin's `/admin/web-search` (general, the strategy, for one person listed, gone people's) and `/admin/people/{id}/web-search` (theirs, and a switch for each general one); the admin's Install tab rows with each person's use, each out or refused row linking to its settings; the step row of `web_search` saying who answered when it was not the first tried (`steps.ts`).
- **Proof**: Go tests on stand-ins on this machine: a person's routes never reach the admin's providers or another person's; no reply holds a key, for both vaults, through `verify`'s `no keys in output` (a new surface); the admin's per-person figures equal the count of answered searches in each person's audit log; a gone person's provider listed and removable. `npm test` for the words and the record line. A look in a browser on port 7996 with a data folder inside the worktree.

Not built here: the live check with real providers (P7-07's gate); the mockups (P1-07).

## Result

Provisional on the settings mockups (P1-07), for the screens only; the server side is done. Journal `docs/journal/2026-11-29-agents-026.md`, decisions 0910 to 0915, `docs/architecture/web-search.md`, "The screens (P7-08)".

- A person's routes (`/api/v1/web-search`, five) and the admin's (`/api/v1/admin/web-search`, six), keys written and never returned; the admin's view handed the web tools' functions by `internal/app/search.go`.
- Settings → Web search, Operations' Web search rows, the admin's Web search → General and A person → Web search, the Install tab's rows (each out or refused provider linking to its settings), and the `web_search` step row naming the provider that answered after another.
- A provider for a person who is gone is listed so, with only a remove button; its key stays until the admin removes it (the owner's answer).
- Proof: `routes_test.go`, `internal/app/websearch_test.go` (the admin's figures equal the audit log's), `searchWords.test.ts`, and `no keys in output`'s new surface "the web search screens". Seen in a browser on port 7996.
