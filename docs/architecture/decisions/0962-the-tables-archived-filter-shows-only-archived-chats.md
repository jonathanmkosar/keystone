# 0962. The table's archived filter shows only archived chats, and without it they are nowhere in the table

November 29, 2026 · decided in P10-13

## The question

Every other filter of the table of every chat narrows: a chat must wear every mark named. The contract's `archived` filter is different: without it, archived chats are left out; with it, only they are shown. How does it sit with the other filters and the search?

## The decision

- **It is a filter like the others in the call**: `filter=archived`, alone or with the rest, separated by commas, and `TableReply.filters` gives it back.
- **It also decides the rest.** A chat's archived flag must equal whether `archived` was named (`tableLine.wears`). Without it, an archived chat is left out of the rows, the `total`, the `ids` for "select all that match", and a search, before the order and the page are worked out. With it, a chat that is not archived is left out. With it and other filters, an archived chat must wear those marks too.
- **The row says `archived`** (with `omitempty`), so it is there only on rows the archived filter shows.
- **`web/app/src/manageCalls.ts`** lists `archived` in its `filters`, so the `Filter` type takes it. The Chats screen's chips are unchanged; the Recents screen (P10-14) draws the Archived view.

## Why

- The spec says archived chats are found only under that filter, search included. Narrowing after the search keeps one code path for every filter.
- Leaving archived chats out of `total` and `ids` keeps "Select all N that match" true to what is shown, so a batch delete never reaches chats the person cannot see.

## What it costs

- `filter=archived` reads as "only archived", not "archived too". A view of every chat, archived or not, would need a new filter; no screen asks for one.
