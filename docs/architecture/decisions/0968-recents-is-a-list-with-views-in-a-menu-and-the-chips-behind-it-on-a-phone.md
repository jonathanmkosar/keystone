# 0968. Recents is a list, with its views in a menu and the chips behind it on a phone

November 29, 2026 · decided in P10-14

## The question

The spec turns the Chats table into Recents: rows of a title and "New · 14 minutes ago", a … menu with Select chats and the views All, Pinned and Archived, search kept, sort and the chips reachable. What becomes of the table's columns, the Starred chip and select and delete?

## The decision

- **Rows, not a table.** Each row is the kind's icon, a pin mark, the title, then when it was last active ("Just now", "14 minutes ago", "3 hours ago", "Yesterday", "4 days ago", then the date), "New ·" before it while unread, and the project's name. While searching, what the search found is under it. The marks (imported, sensitive, shared, incognito) stay on a wide screen. The message count and the column headings go; Size stays a sort.
- **The views are the address**: `/chats`, `/chats?view=pinned`, `/chats?view=archived`. Pinned asks the table for `starred`; Archived for P10-13's `archived` filter. The view's name shows beside the title when it is not All.
- **The Starred chip leaves the chips**, since Pinned is a view; Imported, In a project, Tasks and Sub-agents stay.
- **Select chats is a mode**: checkboxes appear, with Select all shown and select all that match as before, and the bar has Clear, Archive (Unarchive in Archived) and Delete. Archive is one call a chat; delete keeps its batches and its confirmation, which now also says to archive a chat to keep it.
- **On a phone** the chips and the sort are behind the … menu (Sort and filters); the search box stays on the screen.
- An archived chat's row has Unarchive and Delete on it.

## Why

- The spec and the owner's screenshots draw a list; a time in words reads at a glance where a date column does not.
- A view in the address can be linked and survives a reload.
- Checkboxes on every row were what made the table busy; most visits only open a chat.

## What it costs

- The message count is no longer shown; sorting by Size still orders by it.
- Archiving many chats is many calls, one after another, with the note saying how many were done if one fails.
