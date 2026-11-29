# 0967. The side menu reads kinds from the chats table, and unread from this browser

November 29, 2026 · decided in P10-14

## The question

Each row is to show its kind (a chat, a project's chat, a scheduled run, an agent run) and an unread dot. The chats list (`GET /api/v1/chats`) says neither. Where does each come from, with no change to the server in this item?

## The decision

- **Kinds come from the chats table** (`GET /api/v1/chats/table`, P4-06), which already marks a chat's project, task and sub-agent. The menu reads its newest page for the chats on screen it does not know, and the starred page when a pinned chat is still unknown; again when a row's menu moves a chat or the projects change. A chat the table does not list is a plain chat. A run is shown as its run first, then a sub-agent's, then a project's.
- **Unread is this browser's**: `seen.ts` keeps in `localStorage` the time of each chat's last message when it was last open (at most 500 chats), and the moment it started keeping track. A chat is unread when its last message is later than that. The open chat is seen as its replies come. Nothing is sent to the server.
- A chat at work shows a ring, not the dot, from `busy` in the list (and `busy` or `working` in the table).

## Why

- The table is built and tested, with the fields needed; a second route or new fields on the list would change the server in a screens-only item, beside P10-13's changes to the same handlers.
- Unread on the server would need a per-person read mark written on every open. The owner's ask is a glance in one menu; this browser's record gives it without a schema change.

## What it costs

- One more call when the menu meets chats it does not know. A chat moved into a project from its own header shows its new kind once the projects list changes or the page is reloaded.
- Unread does not follow the person to another browser, and a cleared browser starts again with nothing lit. If the owner wants it to follow him, a server read mark is a later item.
