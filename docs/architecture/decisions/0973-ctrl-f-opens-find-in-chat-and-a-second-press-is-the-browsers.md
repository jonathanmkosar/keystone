# 0973. Ctrl+F opens Find in chat while a chat is open; a second press is the browser's

November 29, 2026 · decided in P10-15

## The question

The task asks for Ctrl+F or Cmd+F to open Find in chat, "if that does not clash badly with the browser". Taking the browser's own find away can annoy a person who wants it.

## The decision

- **While a chat is open**, Ctrl+F, or Cmd+F on a Mac, opens Keystone's find bar and puts the focus in its box, its words chosen. With Shift or Alt it is left alone.
- **A second press while the box has the focus is left to the browser**, so the browser's own find is one more press away.
- **A person setting**, `interface.find_shortcut` (on by default), turns the shortcut off; the menu's Find in chat still opens the bar.
- Anywhere but a chat the keys are the browser's.

## Why

- The browser's find cannot step through a long chat's messages as drawn while the conversation loads, and it searches the side menu and the composer too; Keystone's is what a person means in a chat.
- The second press and the setting keep the browser's find within reach.

## What it costs

- A person used to Ctrl+F in every page meets Keystone's bar first in a chat.