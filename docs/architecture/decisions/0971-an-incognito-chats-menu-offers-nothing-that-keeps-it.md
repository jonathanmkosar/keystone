# 0971. An incognito chat's menu offers nothing that keeps it, and an archived chat stays open

November 29, 2026 · decided in P10-15

## The question

The item's proof asks for the menu's rows in each state: incognito, in a project, archived. Which rows does each state have, and what does Archive do to the open chat?

## The decision

- **Incognito**: New chat, Find in chat, Conversation outline, Rename and Delete. Not Pin, Share, Hand off, Add to project or Archive. Share and Hand off were already hidden for an incognito chat (decision 0361); an incognito chat is deleted when it is left (decision 0372), so pinning, archiving or filing it in a project would keep nothing.
- **In a project**: the project's row says Move, with the project's name as its state; its choices move the chat, take it out, or open the project, as the header's chip does.
- **Archived** (P10-13's contract, `archiveCalls.ts`): the row says Unarchive, and Pin stays, since archiving keeps the pin. Archiving does not leave the chat: it stays open, a note at the top says it is out of Recents and that a new message or Unarchive brings it back, and the side menu (P10-14) leaves it out.
- **A turn running**: only Hand off waits, as before.

## Why

- A row that does nothing useful is a row the person must read past.
- Leaving the chat on Archive would hide the note and the way back, and the owner's screenshots do not show where an archived chat goes.

## What it costs

- An archived chat can be opened from its address and used as any other; the first message brings it back, which the contract says.
- Against a server before P10-13 the archive call is accepted and the flag never comes back, so Archive seems to do nothing until P10-13 is merged.