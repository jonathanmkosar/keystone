# 0975. Settings is a home of grouped rows, and with room the home stays beside the screen

November 29, 2026 · decided in P10-16

## The question

The spec's section 5 turns Settings' row of tabs into grouped lists: a row opens its screen with a back arrow, and on a wide screen the list is a left column with the screen beside it. What is `/settings` itself, where does the line between narrow and wide fall, and how does a deep link behave at each width?

## The decision

- **`/settings` is the home**: the page title, the Account group, the Appearance tiles, the Chats, App and Activity groups, and Sign out. It no longer jumps to `/settings/profile`.
- **One page draws both.** `Settings.tsx` always renders the home and the screen side by side in `.set-split`, with `at-home` or `has-screen` on it. On a narrow screen CSS shows only one of them: the home at `/settings`, the screen (with "‹ Settings" above it) anywhere else. With room both show and the back arrow is hidden; the open screen's row is lit, and `/settings` has a quiet line beside the home ("Choose a screen from the list.").
- **The line is a container query, 920 pixels of the settings column**, not a media query on the window. The sidebar takes a varying width, so the window's width says little about the room Settings has. At 920 the screen keeps about 580 pixels beside a 300-pixel list, which is what General's rows need.
- **A deep link opens its screen directly at every width.** No redirect goes through the home.
- **A screen opened from a row starts at its top**: the page's scroller goes back to the top when the screen changes, so a row near the foot of the home does not open its screen half-scrolled.

## Why

- The reference app's Settings is a list first, a screen second; a phone shows one at a time and a wide screen has room for both.
- Drawing both every time and hiding one with CSS keeps a single set of routes, so every address that worked keeps working, and the width can change (a phone turned, a window resized) without a navigation.

## What it costs

- On a narrow screen the hidden half is still in the page; it is a short list of links, so this is cheap.
- A wide window at `/settings` shows a mostly empty right side until a row is chosen.
