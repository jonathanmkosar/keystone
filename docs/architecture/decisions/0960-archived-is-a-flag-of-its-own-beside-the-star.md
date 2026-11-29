# 0960. Archived is a flag of its own beside the star, and only the person's lists leave it out

November 29, 2026 · decided in P10-13

## The question

The contract gives a chat an `archived` flag that the list of chats and the table of every chat leave out. Where is it kept, what does it do to the star (which the screens now call Pin), and which readers of the chat record leave archived chats out?

## The decision

- **A column of its own**, `chats.archived`, 0 or 1, not a time and not a state shared with the star. A chat can be starred and archived at once; archiving keeps the star, and bringing the chat back shows it pinned again. The side menu shows it in neither Pinned nor Recents while it is archived, because the starred list leaves archived chats out too.
- **`chat.Filter.Archived` has three values**, and the zero value is `ArchivedToo`: every chat. Every reader that counts or walks chats (the test tenant, backups, the importer, the past-chat search) keeps counting them all with no change. Only the two lists a person reads ask for `ArchivedLeftOut`: `GET /api/v1/chats` and the table.
- **`GET /api/v1/chats?archived=` takes one value, `only`.** Absent leaves archived chats out. `true`, `false`, `all` or anything else is refused (400), so a typo never quietly shows the wrong list. A list of every chat, archived or not, is not offered: no screen in the spec needs one.
- **Opening a chat by its id still works**, and it says `archived`. Archiving hides a chat from the person's lists; it is not a lock and not a delete.

## Why

- The spec says archiving keeps the pin, so the two cannot be one field.
- A zero value that leaves chats out would silently change the behaviour of every existing caller of `List`; the default that changes nothing is the safe one, and the two lists that must change say so.
- One accepted value is the whole of the contract (`?archived=only`); refusing the rest keeps the door narrow until a screen asks for more.

## What it costs

- A new caller of `List` that builds a person's list must remember to ask for `ArchivedLeftOut`. The two that exist do, and tests hold them.
- A project's page lists its chats with archived ones among them, each marked `archived`. The spec does not say; a question for the owner is in the item's Result.
