# 0999. Effort is its own page of the model menu

December 2, 2026 · decided in P10-20

## The question

P10-19 (decision 0996) put the thinking levels under the models in one long menu. On the owner's phone that was a sheet of thirteen rows that scrolled. He sent screenshots of the menu he wants: the models as one card, an Effort row with the level in force and a caret, and the levels on a page of their own with a back caret. What changes, and what does the menu call thinking?

## The decision

- **Two pages in one menu.** The models page: the heading, the models as one card (Auto first), their notes, then the Effort row, Models and keys and, on a phone, the footnote. The Effort row opens the Effort page in the same sheet or popover: a back caret, the title, the levels as one card, the thinking line. It is one menu with one `role="menu"`, so arrow keys, Tab and the sheet's own closing work as before.
- **Picking a level goes back to the models**, where the Effort row shows it. A level that could not be saved keeps the page open with its problem. Picking a model still closes the menu. Escape and the left arrow on the Effort page go back to the models rather than closing.
- **The menu calls it Effort**, as the owner does. The chip's accessible name, the settings and the API keep "thinking": the levels are the same levels.
- **The card and the right-hand check** for the models and the levels, as in his screenshots, drawn from Keystone's tokens on a computer and a phone alike, so the two do not drift.
- The menu opens on the models page every time.

## Why

- The levels no longer push the models and Models and keys down a scrolling sheet; each page fits a phone's screen.
- One menu with two pages keeps the focus handling, the sheet and the chip of P10-19.

## What it costs

- A level is two taps away instead of one.
- Decision 0996's "a level keeps the menu open" is replaced: a level goes back to the models page, and the menu stays open there.
