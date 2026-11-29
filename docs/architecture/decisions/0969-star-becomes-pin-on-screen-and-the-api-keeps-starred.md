# 0969. Star becomes Pin on screen, and the API keeps `starred`

November 29, 2026 · decided in P10-14

## The question

The spec renames Star to Pin "everywhere on screen" and keeps `starred` in the API. Pinned projects are new. How far does this item take the rename, and how do a pinned chat and a pinned project sit together?

## The decision

- **In the screens this item owns, Star is Pin**: the side menu's group is Pinned, the row menu says Pin and Unpin, the Recents view is Pinned, and a pinned chat's mark on its row is the pin icon. The chat's own header (P10-15) renames its Star there.
- **The API, the stored field and the table's filter keep `starred`.** The screens read and write it under the new word.
- **Pinned holds both**: pinned projects first, then pinned chats newest first. A pinned project shows only in Pinned, not also under Projects. The project's pin is P10-13's `pinned` field, read through `isPinnedProject` in `archiveCalls.ts`.
- A message's own Pin (kept in every call, P5-02) is renamed "Keep in context" in P10-15, so Pin means one thing.

## Why

- Renaming the field would change the server, the OpenAPI document, the audit log's words and the import of New Keystone chats for a word on a button.
- Projects first keeps the few containers above the many chats.

## What it costs

- The code says starred where the screen says pinned; the comments say so where they meet.
- Until P10-15 merges, the chat header still says Star.
