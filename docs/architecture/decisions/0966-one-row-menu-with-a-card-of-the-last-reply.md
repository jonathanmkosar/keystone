# 0966. One row menu, with a card of the last reply, for the side menu and Recents

November 29, 2026 · decided in P10-14

## The question

The spec gives a chat's row a menu in the side menu and on the Recents screen, and a long press on a phone that shows the chat's title and the opening lines of its last reply. One component or two, where does it open, and where do Rename, Share, the project and Delete happen?

## The decision

- **One component**, `RowMenu` in `RowMenu.tsx`, with `useRowMenu` for the ways to open it: the row's … button, a long press of 450 ms on a touch screen (a move of more than 10 pixels cancels it, and the tap that ends it does not open the chat), and a right-click.
- **A layer over the page** (`MenuLayer`, drawn into the body): beside the row on a wide screen, kept inside the window; across the screen near the row on a phone, over a dimmed, blurred scrim.
- **Two cards**: the kind, the title and the last reply's opening lines, read with `openChat` when the menu opens; then the menu: Pin, Rename, Share, Add to project, Archive, a divider, Delete in red.
- **Every step happens in the menu's own card**, with Back: a title box and Save; the share link's view, Make a link, and the address shown once with Copy; the projects, with Take it out of; Delete's question, which says there is no undo. Escape steps back, then closes.
- **The side menu's chats list is kept up to date by the menu** (`put` and `drop`), and the screen it was opened from is told what changed.

## Why

- The spec asks for the same actions in both places; one component keeps the words, the order and the refusals the same.
- Opening steps in place keeps a phone's thumb where it was and needs no second dialog.
- The opening lines need the chat's messages, which the lists do not carry; reading them when the menu opens costs one call, only when it is asked for.

## What it costs

- A chat with a very long branch is read whole to show three lines. The read is the one the chat screen makes.
- A touch screen's side menu has no …: a long press is the only way there.
