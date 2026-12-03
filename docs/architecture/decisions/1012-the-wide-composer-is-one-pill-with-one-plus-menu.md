# 1012. The wide composer is one pill with one + menu

December 3, 2026 · decided in the interface lane, on the owner's word that day ("build all 1.-8")

## The question

The owner's canvas of December 2026 draws the composer on a wide screen as one pill: a round +, "Message Keystone", the microphone and a round copper send button. Everything else is in one menu the + opens: files, location, attaching a chat, research, then under a rule connectors, style and the model. What is switched on for the next message shows as a chip inside the composer. The home board puts Incognito in the header and a line under the composer about Auto and mistakes, and the phone's quick buttons over its composer, wrapped.

The app drew a card: a three-line box over a row of seven separate controls, the research terms in a paragraph above it, the attached chats in a strip above it, Incognito as a switch under it. What moves, and what is kept?

## The decision

**The canvas, on every wide composer: the new chat's, a chat's and a project's.** `web/app/src/Composer.tsx`, `PlusMenu.tsx`, `composer-pill.css`.

- **The pill.** One element, as the phone's is: the + and the buttons join the form through `display: contents` and the box sits between them. It is one line tall at rest and grows with what is typed. Its words are "Message Keystone"; a project's composer keeps "Start a chat in …". Enter still sends and Shift with Enter still makes a line: that is the box's title now, not a hint in the row.
- **The + menu.** `PlusMenu` hangs a panel from the +. Each control in it draws itself as a row, the same way it does in the phone's + sheet (decision 0590), through the same `useSheet()`; its own picker opens under its row while the others step aside. The model picker gained that row. The menu opens under the + where the window has the room and over it where it has not (`menuOpensUp`), and is never taller than the side it opens on. It stays in the page while closed, so the controls keep what they read and the file picker's box outlives the press.
- **Chips inside the composer.** The chats attached to a chat, each with its remove button; and Research while it is on, in the soft copper, "Research, up to $5.00", with a button that turns it off. The chip's title carries the rest of the task's terms.
- **The research paragraph** above the composer is drawn on a wide screen only when the task would not start as the person expects: every agent paused, or as many tasks under way as there may be. On a phone it is as it was.
- **Incognito** is a pill at the right of the new chat's header. While it is on, the line that says what incognito means stands under the greeting, as it does on a phone. The switch under the composer is gone.
- **The line under the composer** says what will answer and then the caution: "Auto picks the model. Keystone can make mistakes, so check what matters against its sources." With a model picked by hand it names the model. The new chat screen has the line now; a chat's line uses the same words (`composerNote`).
- **The phone's quick buttons** stand over its composer, wrapped from the left, not under it in one line that scrolls sideways.
- **The loading frame** (decision 1010) draws the pill, a bar for the line under it, and the phone's quick buttons over its composer, so nothing moves when the person arrives.

The phone's composer and its sheet are as they were.

## Why

- **One way to draw a control's row.** The phone's sheet already taught every control to be a row with its state and its picker under it. The wide menu reuses that, so there is one piece of code for each control's row and the two widths cannot drift apart.
- **The spend stays in sight.** The paragraph told the person what a research task may spend before they sent the message. The chip keeps the figure on the screen and the rest one hover away; the two cases that change what happens next still get their sentence.
- **The model has to show somewhere.** With the picker inside the menu, the line under the composer is the one place that says what will answer without opening anything. So it names it, in a sentence.
- **Measured, not guessed.** The menu's side is decided from its own height and the room each side of the +, so a short window or a chat's composer at the foot needs no rule of its own.

## What it costs

- Changing the model, the style or a connector is two presses on a wide screen where it was one.
- The research terms other than the budget are behind a hover on a wide screen.
- "Attach a chat" has no button of its own over the composer; with nothing attached, nothing is drawn there.
- The controls' own buttons, drawn when they sat in the composer's row, are no longer reached by any screen. They are left in the code for now and are to be taken out.
- The test tenant has no model registry, so its new chat's menu has no Model row and its line is the caution alone.

## What would change it

The owner finding two presses too many for the model: the picker would come back beside the microphone. A board for the phone's composer that differs from the sheet.
