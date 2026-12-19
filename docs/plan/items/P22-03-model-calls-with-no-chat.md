# P22-03. Model calls with no chat, always local or trusted

Status: done
Lane: models
Depends on: nothing
Owner gate: None.
Built without the gate: Everything.
Scope: A small package that chooses where a model call with no chat behind it may go, and makes it with its record: always sensitive, for the new routing kinds `sort` and `brief`. It refuses a hosted model that is not trusted, whatever the settings say, and is among the guards of fixed rule 3.
Proof: `go test ./internal/aside`: a route whose rule, default and fallback are hosted holds only local and trusted models; a call to a hosted model is refused, recorded and not sent; every call leaves a started entry, an end entry and a usage record. `fixed rules` in `verify` holds the package to reading no setting.

See `docs/plan/SPEC-version-five.md`, step 1, for what this item is for, and `docs/plan/PARALLEL.md` for lanes and gates.

## Why now

Sorting mail (P22-10, P22-11) and the brief (P22-13) are model calls with no chat. P6-10 already made one, a memory page written again, with its routing inside `internal/turn`. The rule for all of them needed one home before the second caller.

## Built, December 19, 2026 (models 017, decision 1039)

1. `internal/aside`: `Kinds`, `Choose`, `Run`, in the shape of `internal/decision`.
2. `routing.KindSort` and `routing.KindBrief`, with the settings `routing.sort_model` and `routing.brief_model`.
3. `routedAside` in `internal/turn` plans its route with `aside.Choose`.
4. `tools/verify/aside.go`: the package's doc, and its place among the guards of the sensitive content rule.
5. `docs/architecture/aside-calls.md`.

## What is left

- A standing check of its own in `verify`, with a marker word a hosted model must never see. It comes with the first caller that sorts real content (P22-10).
- The page rewrite's call through `aside.Run`. It is routed here and recorded by the turn runner, with the same three records.
