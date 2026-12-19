# P6-09. A person's own pages, and bringing memory in

Status: provisional
Lane: knowledge + interface
Depends on: P6-02, P6-07
Owner gate: The owner's own export is brought into his own install by him, or on his word: it opens his vault. He looks at the screens on his phone.
Built without the gate: Everything, proven on invented pages.
Scope: The Memory screen as groups of pages after the owner's reference of December 18, 2026; a page of the person's own, written, changed and removed; a zip of Markdown pages, such as another assistant's memory export, brought in whole.
Proof: An invented export is brought in over the route and from the command, listed by group with each page's opening line, found by search, and brought in again with nothing changed; a page is read, changed and removed; another person sees none of it.

See `docs/plan/PLAN.md` for the design this item delivers, and `docs/plan/PARALLEL.md` for lanes and gates.

## Why now

On December 18, 2026 the owner sent screenshots of the memory of the assistant he uses elsewhere, with its export, and asked for Keystone's memory to look like it and be filled from it. P6-07's Memory screen was provisional on a mockup (P1-06) that was never drawn; this is the reference it waited for. P6-02 left a Markdown folder unbuilt, with the question in `STATE.md`; this builds the way in.

## Built, December 19, 2026 (knowledge 013, decision 1033)

1. **The store takes a page.** `knowledge.Capabilities.WritePage`, with `WritePage` and `RemovePage` on the interface. The built-in store has them; Waymarks and `none` answer that they do not. The contract suite has a `write page` check.
2. **The opening line and the last change.** `knowledge.Lead` is a page's first paragraph of plain words; `Entry.Summary` and `Entry.Updated` carry it and the time into a list.
3. **An export is read and brought in** (`internal/knowledge/memory/pages.go`): each folder a space, each file a page, replaced by place, with what was skipped named.
4. **Routes** (`internal/turn/memorypages.go`): one page whole, a new page, a change, a removal, and the import.
5. **The command**: `tenant pages check` and `tenant pages import`.
6. **The screens**: the list of groups, a page, a new page, and the facts from chats as a row of each group.

Node was installed on the Mac mini with Homebrew to rebuild `web/dist`.

## Seen

On a scratch install with the invented test person, at a phone's size in the dark theme: an invented export of 14 pages came in through Import, the groups were listed as You, Topics, Areas, People and two more, and a page opened with its opening line and its words.

The owner's own export was read with `pages check`, which opens no tenant and prints no page's words: 66 pages, none skipped, in 16 groups.

## What is left

- **Provisional on the owner:** his export brought into his own person, from the Memory screen's Import or with `go run ./tools/tenant pages import <his id> <the zip>`; his look at the screens on his phone.
- Telling Keystone what to change in words, so a model rewrites a page: after P22-03, model calls with no chat.
- Writing the store out as Markdown; marking a group sensitive from the screen.
