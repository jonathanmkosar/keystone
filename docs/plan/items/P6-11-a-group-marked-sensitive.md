# P6-11. A group marked sensitive from the Memory screen

Status: provisional
Lane: knowledge + interface
Depends on: P6-09
Owner gate: The owner marks his own groups; which are private is his to say.
Built without the gate: Everything, proven on invented pages.
Scope: Each group of the Memory screen can be marked sensitive, and normal again after asking. The store takes the label through its interface.
Proof: A group is marked, and its pages read as sensitive in a read, the catalog and a search; another person's group of the same name is untouched; an export brought in again leaves the label.

See `docs/plan/PLAN.md` for the design this item delivers, and `docs/plan/PARALLEL.md` for lanes and gates.

## Why now

P6-09 brings an export into normal spaces and left the person no way to say which are private. Fixed rule 3 rests on that label.

## Built, December 19, 2026 (knowledge 015, decision 1035)

1. `knowledge.Capabilities.SetLabel` and `Store.SetLabel`; the built-in store has it, Waymarks and `none` answer that they do not; the contract suite has a `set label` check.
2. `PUT /memory/spaces/{name}` in `internal/turn/memorylabel.go`, and `store.can_label` in `GET /memory`.
3. **Mark sensitive** and **Mark normal** on each group's head in `web/app/src/Memory.tsx`, the second with a question first.

## Seen

On a scratch install with the invented test person, at a phone's size in the dark theme: a group was marked sensitive with one tap and showed its badge, and Mark normal asked first.

## What is left

- **Provisional on the owner:** his own groups, marked by him.
- A label on one page rather than its whole group.
- Removing the vectors a hosted embedding model made before a group was marked.
