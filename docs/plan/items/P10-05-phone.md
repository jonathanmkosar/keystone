# P10-05. Phone layouts and access

Status: provisional: waits on the owner's day of use from the phone, and on the phone mockups' approval (P1-07)
Lane: interface
Depends on: P4-04
Owner gate: Approval of the phone mockups (P1-07), and the owner's decision on access from outside the home network.
Built without the gate: Phone layouts from the drafts, and access on the home network.
Scope: Responsive layouts from the phone mockups; access over the home network now, the remote path once the owner decides.
Proof: The owner uses Keystone from the phone for a day.

See `docs/plan/PLAN.md` for the design this item delivers, and `docs/plan/PARALLEL.md` for lanes and gates.

## Plan and result

### Plan, December 20, 2026

The owner asked for this item to be started on December 20, 2026. He already uses Keystone from his iPhone every day through a tunnel on his own host name, and many phone faults were fixed one at a time (the chat locking, the composer pill, tables in replies, the approval cards). So this is not a first build. It is the pass nobody has done: every screen looked at in a browser at 390 pixels wide, and again at 360 and 430, light and dark, against its phone mockup where one exists (only the three Settings drafts do), and every fault fixed.

What will be built:

1. A look at every screen and state below, on a server built from this branch on port 9202 with a data folder inside the worktree, the file keeper and the test tenant. At each: anything cut off, overlapping or scrolling sideways, a tap target under 44 pixels, text under 12 pixels, a control behind the keyboard area or the home indicator, a sheet that cannot be closed. What was seen is written in the table under "What was seen".
2. Each fault fixed, smallest change first, in the stylesheet the screen already uses and at the breakpoints that file already has. Source and `web/dist/` are committed together. Where a fault has a value behind it, the value is tested; there is no computed-style test.
3. Access: `docs/architecture/` and the runbooks say how a phone reaches Keystone on the home network and through the tunnel; what is missing is added. The private network for the phone is an open owner question (recommended: Tailscale with its lock) and is not built.
4. The write-up: `docs/architecture/web.md`, journal interface 037, this item's status (`provisional`: it waits on the owner's day of use from the phone and on the phone mockups' approval).

Not changed: the structure of `SideMenu.tsx`, `Shell.tsx`, `Memory.tsx`, `DictationControls.tsx` and `Approval.tsx`, which other lanes are working in; only small fixes to their styles.

The screens and states: sign-in; home (new chat); a chat, plain, with tool steps, with a table, with an artifact, with a card waiting; the side menu; Projects and one project; Recents; Artifacts; Agents; Tasks; Scheduled; Memory and its pages; Research; every Settings section; the admin account's screens; a share page; the model menu and the + menu.

Every screen on the list is in the table below.

### What was seen, December 20, 2026

On a server built from this branch on port 9202, as the test tenant. Every row was measured by a script in the page at 360, 390 and 430 pixels wide (anything past the screen, sideways scrolling, a control under 44 pixels, words under 12 pixels, words cut off), and most were looked at in a picture, in dark at 390 and in light at 360 or 430. "Clean" is clean at all three widths, after the fixes.

| Screen | What was wrong | Now |
| --- | --- | --- |
| Sign-in, and the admin's | "For the admin" was a line tall to press | Clean |
| Home (new chat) | Nothing | Clean |
| A chat, plain and with tool steps | The page around the chat could be swiped away, composer and all (its content measured 3,001 pixels tall in a window of 844); a step that opens, Copy, and the links on a sub-agent's lane and a task's note were under 44 | Clean |
| A chat with a table | Nothing since interface 035: a table too wide scrolls in its own box | Clean |
| A chat with an artifact | The card cut its title; the panel's tabs and version were under 44 | Clean; the preview itself not seen |
| A chat with a drawing | The bar over it was 40 | Clean; the drawing itself not seen |
| A chat with a card waiting (a task, a position) | "Show what it will be sent" was a line tall to press | Clean |
| Research: a report's chat and its sub-agents' | Nothing of its own | Clean |
| The side menu | The heading that folds Pinned was under 44, and headings under 12 | Clean |
| The + sheet, with Attach a chat, Connectors and Style | Nothing | Clean |
| The model sheet | The `local` tag was under 12 | Clean |
| The chat's menu: Share, Add to project, Find in chat, outline, Delete | The outline's box was under 44. The outline, left open by a swipe back, covered the chat the next time | Clean |
| The usage ring's sheet | Nothing | Clean |
| Projects, its form, one project, its menu and its instructions | The project's name, its cards' buttons and the way back were under 44 | Clean |
| Recents, its menu, a row's menu, Select chats, Sort and filters | The search box, "Select all shown", the filters (32) and the order (40) | Clean |
| Artifacts, and an artifact's own page | A row's name and "its chat", and the wordmark on the page (22), were under 44 | Clean |
| Agents | Nothing: it says what is to come | Clean |
| Tasks: a task's note and its chat | As a chat | Clean |
| Scheduled, and its form | A run's Open was under 44 | Clean but for a link inside a sentence |
| Memory, a page, changing it, a new page | The switches and "Mark sensitive" were under 44 | Clean |
| Operations | Words under 12, and links in its table were a line tall | Clean; a one-word link is as wide as its word |
| Settings: the list, and its 11 sections, What you changed, Models, Photos, Connectors, Web search, Styles, Usage, Shared links | Small buttons, switches, tick boxes and chips under 44, and words under 12 | Clean but for links inside a sentence |
| Settings, Admin access | A long address ran the page 14 pixels past a 360 pixel screen | Clean |
| The admin: People, adding a person, Install, a person | Open and Disable were 660 pixels to the right of the screen; the tabs were 40; the links to the other pages sat against the edge | Clean but for those three links, which are inside a sentence |
| The admin: Settings, its People, a person's settings | "All people" was 19 tall | Clean |
| The admin: Connectors | The form ran the page 86 pixels past the screen | Clean |
| The admin: Web search | At 360 the row of tabs scrolls sideways, and the fourth is half in view | Left |
| A share page | Nothing | Clean |

Sheets were also looked at with the visible part of the page cut to 470 pixels, as a keyboard does: each stands above it and scrolls inside itself.

### Result, December 20, 2026

Built: the fixes in the table, in the stylesheet each screen already used and at the breakpoints those files had, with one change of behaviour (a chat's menu and outline close with the chat's screen on a phone) and one class given to a link. `docs/architecture/web.md`, "The phone pass", has the rules they left. `docs/runbooks/phone.md` says how a phone reaches Keystone through the tunnel and on the home network, which no page said in one place.

Not proved: a real phone. No mockup draws any of these screens on a phone but Settings, whose three drafts are provisional, so nothing was compared but those. The private network is the owner's open question and is not built.

Left for the owner: use Keystone from the phone for a day. Worth a look first: swipe hard at the top and the foot of a long chat, with and without the keyboard, since the fault in the chat's list may be what still locked it.
