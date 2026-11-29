# P10-15. The chat's menu, Find in chat and the outline

Status: provisional
Lane: interface
Depends on: P10-07
Owner gate: None. The owner's look on his phone.
Built without the gate: Everything; Archive is built against the spec's contract (P10-13, in parallel).
Scope: The spec's section 4: one chat menu on desktop and phone (New chat, Pin, Find in chat, Conversation outline, Share, Rename, Hand off, Add to project or Move, Archive, Delete), Find in chat, the Conversation outline with its search, Star renamed Pin on the chat's screens, and a message's Pin relabelled Keep in context. Not the side menu (P10-14) and not Settings (P10-16).
Proof: Web tests for the find matching and stepping, the outline's narrowing, and the menu's items in each state (incognito, in a project, archived); screenshots at phone and desktop widths, light and dark; verify green.

See `docs/plan/SPEC-menus-and-settings.md` for the gap list and the shared contract, `docs/plan/PLAN.md` for the intent, and `docs/plan/PARALLEL.md` for lanes and gates. The owner's screenshots are reference for layout and behaviour only; Keystone keeps its own look (`design/README.md`).

## Plan

Branch `interface/p10-15-chat-menu-find-and-outline-b`, cut from `reboot` at 11f41d1. A first attempt on `interface/p10-15-chat-menu-find-and-outline` was stopped before any code; its plan and its copy of the contract file are reused.

- **The contract file.** `web/app/src/archiveCalls.ts`, byte for byte as the spec gives it, never changed here.
- **The words and rules as plain functions**, with no browser and no React, each tested in `web/app/test/`:
  - `chatMenuItems.ts`: the menu's rows for a chat's state (incognito, in a project, archived, pinned, a turn running).
  - `chatFind.ts`: matching a query in a message's text (case and accents ignored, across the pieces a message is drawn in), stepping up and down with wrapping, the count's words.
  - `chatOutline.ts`: the outline's entries from the conversation's items (who, the first line, the time), narrowing by the search, the line around a match, the time's words, the person's letter.
- **One menu** (`ChatMenu.tsx`), the same rows on both: on desktop a panel under the title, opened from the title or a … at the header's right; on a phone a sheet, opened from the … or the title. Share and the project's choices open inside it, Delete asks inside it, Rename turns the title into its box. Continued from and Continued in stay links: in the desktop header (`ChatLinks`) and as rows at the foot of the phone's menu. What opens and closes is held in `chatTools.ts`, so the header and the chat's screen share it.
- **Find in chat** (`FindBar.tsx`): a bar under the header, matches lit with the browser's highlight API (the messages' markup is not touched), up and down, Enter and Shift+Enter, a count, Escape closes. Ctrl+F or Cmd+F opens it while a chat is open; a second press while its box has the focus is left to the browser. A person setting, `interface.find_shortcut`, turns the shortcut off.
- **The outline** (`Outline.tsx`): a side panel on desktop and a sheet on a phone, a search box "Words from a message", a row per message with the person's letter or the mark, the name, the first line and the time; a tap scrolls to the message and lights it briefly.
- **Wording.** Star becomes Pin on the chat's screens (the API keeps `starred`); a message's Pin becomes "Keep in context", with an icon of its own.
- **Shared files, as little as possible**: `Shell.tsx`'s header part, `ChatTitle.tsx`, `ChatLinks.tsx`, `Chat.tsx` (the bar and the outline), `App.tsx` (the person to the chat page), `Conversation.tsx` (a `data-item` on each message and each item's time), `layout.ts` (the time), `MessageActions.tsx` (the label), `Projects.tsx` (the project row's name), `PhoneSheet.tsx` (one export), `Icon.tsx` (new icons), `settings/interface.json` (one setting), `web/app/package.json` (the tests).

Left out: the side menu's row menu and the Recents screen (P10-14), Settings (P10-16), the server's archive (P10-13).

## Result

Built, November 29, 2026, on `interface/p10-15-chat-menu-find-and-outline-b`. Journal `docs/journal/2026-11-29-interface-017.md`, decisions 0970 to 0974, "The chat's menu, find and outline" in `docs/architecture/web.md`.

- One chat menu, the same rows on desktop (a panel from the title or the header's new `...`) and on a phone (the sheet from the `...` or the title): New chat, Pin or Unpin, Find in chat, Conversation outline, Share, Rename, Hand off, Add to project or Move, Archive or Unarchive, and Delete in red, which asks first. Continued from and Continued in stay links. An incognito chat has New chat, Find, the outline, Rename and Delete only. Hand off left the desktop header; Share stays there (decisions 0970, 0971).
- Find in chat: a bar under the header, every match lit with the browser's highlight API, case and accents ignored, the count, up and down, Enter and Shift+Enter, Escape; Ctrl+F or Cmd+F opens it in a chat, a second press is the browser's, `interface.find_shortcut` turns it off (decisions 0972, 0973).
- The outline: a side panel on desktop, a sheet on a phone; "Words from a message" narrows it; each row the person's letter or Keystone's mark, You or Keystone, its time and first line; a tap scrolls to the message and lights it.
- Star is Pin on the chat's screens; a message's Pin is "Keep in context", with its own icon; the API keeps `starred` (decision 0974). Archive is built against the spec's contract, `archiveCalls.ts` unchanged.
- Proof: `test/chatFind.test.ts`, `test/chatOutline.test.ts`, `test/chatMenuItems.test.ts` (incognito, in a project, archived, pinned, busy); `npm run build` and `npm test`; `go run ./tools/verify`; screenshots on a stand-in Keystone on port 7963 with the test tenant, at 390 by 844 and 1280 by 800, light and dark.
- Provisional: the owner's look on his phone; Archive until P10-13 is merged.