# 0910. The admin's search screens get the web tools' functions, over plain types

November 29, 2026 · decided in P7-08

## The question

The admin's routes for web search providers (`/api/v1/admin/web-search`) live with the other admin routes, in `internal/adminapi` over a view in `internal/adminview`. The `admin isolation` check forbids both packages to reach `internal/tools/`, where the providers, their states and their counts are kept. How do the admin's screens reach them?

## The decision

As P7-10 did for the admin's connectors: `internal/adminview/search.go` declares plain types of its own (`SearchEntry`, `SearchStanding`, `SearchKept`, `SearchChange`, `SearchCount`, `SearchKind`) and a set of functions it is handed (`SearchOptions`: list, add, change, remove, order, the counts by person, a person's own counts, the kinds). `internal/app/search.go` builds those functions over `internal/tools/web` and hands them to `adminview.NewSearch`. A refusal keeps its kind across: the web package's `ErrBad`, `ErrExists` and `ErrNotFound` become the view's `ErrSearchBad`, `ErrSearchExists` and `ErrSearchNotFound`, so the route answers 400, 409 or 404 with the refusal's own words, and anything else is a 500 that is logged.

The checks themselves stay in one place, the web package (`manage.go`: `AddEntry`, `ChangeEntry`, `RemoveEntry`, `OrderEntries`), which a person's routes use too.

## Why

- **The import rules hold as they are.** Nothing in the admin's packages can reach a person's content through the web tools, and the check is not loosened.
- **One set of checks.** An entry the admin sends and one a person sends are checked by the same code, so the two screens cannot drift.
- **The admin's reply types carry no key field at all**: they are built field by field from the web package's view, and `verify`'s `no keys in output` surface "the web search screens" fails if any reply type gains a field that could carry a key.

## What it costs

- A field added to a provider is added in three places: the web package, the view's plain types, and `internal/app/search.go`. The compiler does not catch a field left out of the last; the test `TestTheWebSearchScreensRoutes` reads what the admin is shown.
