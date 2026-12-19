# P6-13. Memory written out as Markdown

Status: provisional
Lane: knowledge + interface
Depends on: P6-09
Owner gate: The owner's own export, saved by him.
Built without the gate: Everything, proven on invented pages.
Scope: Every page of a person's knowledge store is written out as a zip of Markdown files in the shape the import reads, from the Memory screen and from the tenant tool.
Proof: A store written out and read back into itself changes nothing; read into an empty store, every page is where it was, as it was; another person's export holds none of it.

See `docs/plan/PLAN.md` for the design this item delivers, and `docs/plan/PARALLEL.md` for lanes and gates.

## Why now

P6-09 let a person bring their memory in. Nothing let them take it out. Decision 0060 promised both.

## Built, December 19, 2026 (knowledge 018, decision 1038)

1. `memory.WriteExport`, `FileOf` and `PageFile` in `internal/knowledge/memory/export.go`. The import reads a page's `kind` when its file says one.
2. `GET /memory/export` in `internal/turn/memorypages.go`.
3. `tenant pages export <tenant-id> <new-file.zip>` in `tools/tenant/pages.go`.
4. **Export** on the Memory screen, between Import and New page.

## Seen

On a scratch install with six invented pages: the command wrote six files in their folders, each with its name, description and kind; the route answered a zip named for the day; the three buttons fit a phone's width.

## What is left

- **Provisional on the owner:** his own export, saved by him. Nothing of his was read or written here.
- A folder of Markdown kept in step with the store.
- The export from the iPhone app.
