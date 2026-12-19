# P6-10. A page changed by asking

Status: provisional
Lane: knowledge + interface
Depends on: P6-09
Owner gate: The owner tries it on his own install, where the model is his local one.
Built without the gate: Everything, proven with the test tenant's recorded answers and with stand-in models.
Scope: Under a page of the person's own, one field: say what to change, and a model that is local or trusted writes the page again.
Proof: On the test tenant a page is changed by one sentence, with the call in the audit log and the usage records; an answer that is no page changes nothing; with only a hosted model that is not trusted, nothing is sent.

See `docs/plan/PLAN.md` for the design this item delivers, and `docs/plan/PARALLEL.md` for lanes and gates.

## Why now

The owner's reference of December 18, 2026 has the field under every page. P6-09 left it for a model call with no chat.

## Built, December 19, 2026 (knowledge 014, decision 1034)

1. `internal/knowledge/memory/revise.go`: the settings, the request, and reading the model's answer by its three marks.
2. `internal/turn/memoryrevise.go`: `routedAside`, the route of a call with no chat, always sensitive; and `POST /memory/pages/{id}/revise`.
3. Four settings under `knowledge.memory_revise_`.
4. Two recorded answers for the test tenant, in `fixtures/test-tenant/turns/memory.json`.
5. The field at the foot of the page screen, in `web/app/src/Memory.tsx`.

## Second pass, December 19, 2026 (knowledge 017, decision 1037)

After a rewrite the page screen says which of the title, the opening line and the words were altered, and offers **Put it back**: the page as it was, held by the open screen and saved through the page's own route. `revisedWords` in `web/app/src/memoryPages.ts` has the rule and its test. Seen on a scratch install: a rewrite that replaced all three, then the page put back.

## Seen

On a scratch install with the invented test person, at a phone's size in the dark theme: the field sits at the foot of the page; an invented sentence sent from it changed the page's second line, and the page shown was the page kept.

## What is left

- **Provisional on the owner:** a try on his own install with his local model. No model of his was called here.
- A word-by-word view of what a change altered. The screen names which parts changed and offers Put it back (below).
- The same from the list of pages, where the sentence finds its page.
- P22-03 lifts `routedAside` into the package for calls with no chat.
