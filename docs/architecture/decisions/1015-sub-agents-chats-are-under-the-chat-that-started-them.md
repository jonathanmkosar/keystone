# 1015. A sub-agent's chat is under the chat that started it

December 3, 2026 · decided in the interface lane, from the owner's canvas boards that day

## The question

The owner's canvas has two side menu boards, "Side menu, sub-agents tucked under their chat" and "Phone menu, 44 px rows". The menu as built listed every sub-agent's chat as a chat of its own, so one call of three sub-agents put three rows in Recents (an open question in [sub-agents.md](../sub-agents.md)). Its Agents place said nothing of what was running, its headings were capitals, its rows were 36 pixels on a phone, and the initial at its foot was frosted glass.

How does the page know which chat is a sub-agent's, and under which chat it goes? And where does the running count come from?

## The decision

**The server names the parent, and the page tucks the chat under it.**

- **`parent_chat_id` on `Chat`.** Every route that gives a chat gives it on a sub-agent's own chat: the chat whose turn started it, or a research task's own chat for one of its parts. It is read from the `subagents` table in the signed-in person's store (`withParents` in `internal/turn/parents.go`), so nothing new is kept, and one person's chats never name another's. Absent on every other chat, and once the parent is deleted, since the sub-agent's row goes with it.
- **`subagents` in the switch's reply.** `GET /agents` counts the person's sub-agents that have not ended (`subagents.Working`) beside `working` and `held`. They are not runs: the switch's own counts leave them out, and a pause does not wait for them.
- **The menu.** `tuckSubagents` in `sideMenuRules.ts` takes the sub-agents' chats out of the rows and puts them under their parent, behind a count at the parent's row's end, closed until asked. The open chat's parent opens by itself. One level only. The Agents row shows "1 running", the two counts added, read whenever the chat list is read.
- **The look.** Headings in sentence case at 12 pixels; rows 44 pixels tall at 760 and under, through one `--row-h`; the initial a solid round in the keystone's colour. On a phone the head shows Search and Close at 44 pixels, as the board draws it.

## Why

- **A field, not a second list.** The page already holds the chat list; one field on its rows puts each chat in place with no other call, and a chat read alone or renamed keeps its place.
- **Read, not kept.** The `subagents` table already holds both chats. A copy in the chat's own row would be one more thing to keep in step, and to delete.
- **One level.** A sub-agent cannot start sub-agents today; if one ever could, a chat two folds down would be lost. So a chat whose parent is itself tucked stays a row of its own.
- **No timer.** The running count is read with the list, which is read again when a turn ends and on the way in. A count a few seconds old is cheaper than a call every few seconds from every open page.

## What it costs

- One more query on every chat list, and one more call to `GET /agents` with it.
- A sub-agent's chat whose parent is past what the server lists, or archived, is still a row of its own.
- The count does not change while the page sits still with no turn ending.
- A background task's chat is still a row of its own: it is the person's, and the board tucks sub-agents only.

## What would change it

The owner wanting tasks tucked too, or sub-agents able to start sub-agents, or a live count on the Agents row.
