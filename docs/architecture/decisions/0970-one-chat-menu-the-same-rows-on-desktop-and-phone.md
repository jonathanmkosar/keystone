# 0970. One chat menu, the same rows on desktop and on a phone

November 29, 2026 · decided in P10-15

## The question

The spec's section 4 asks for one chat menu on both, opened from the title on desktop and the … on a phone, after the owner's screenshots of another app. Until now the desktop title opened Rename, Star and Delete, the header held Hand off and Share, and the phone's … opened a sheet with Share, Hand off, the project and the links. How is one menu drawn on two screens, and what stays in the desktop header?

## The decision

- **One list of rows** (`chatMenuItems.ts`), drawn by one component (`ChatMenu.tsx`) with the phone sheet's rows (`SheetRow`). On a phone the rows are in the sheet (`PhoneSheet.tsx`), opened from the … or the title. On desktop they are in a panel hanging from the title, or from a … added at the header's right, made compact by `chat-tools.css`. `SheetScope`, one export added to `PhoneSheet.tsx`, lets Share and the project draw themselves as rows in the desktop panel too, with their choices opening inside it.
- **Delete asks inside the menu**: the rows give way to the question and Delete or Keep. **Rename** closes the menu and turns the title into its box, as before.
- **The desktop header** keeps Share, where the approved mockups draw it, and the links Continued from and Continued in. **Hand off leaves the header** for the menu. On a phone the links are rows at the menu's foot, as before.
- **What is open** (the menu and its opener, the rename box, the find bar, the outline) is held in `chatTools.ts`, outside the screens, as `attached.ts` holds a chat's links: the header opens them and the chat's screen draws the bar and the outline. Opening another chat starts with everything closed.

## Why

- One list means the two screens cannot drift apart, and the tests check the list once for every state.
- The sheet's rows already carry Share's and the project's phone branches; reusing them on desktop needed one export, not a second set of controls.
- Share in the header is in the approved mockups; Hand off was not, and the menu is where the owner's screenshots put such actions.

## What it costs

- Share is in two places on desktop, the header and the menu, each with its own popover.
- The desktop rows are the sheet's rows made smaller by CSS, so a change to the sheet's rows shows in the desktop menu too.
- No mockup draws the menu: provisional until the owner looks at it.