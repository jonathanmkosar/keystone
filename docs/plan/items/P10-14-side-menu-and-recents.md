# P10-14. The side menu and the Recents screen

Status: provisional
Lane: interface
Depends on: P10-07
Owner gate: None. The owner's look on his phone.
Built without the gate: Everything; archive and project pins are built against the spec's contract (P10-13, in parallel).
Scope: The spec's sections 1, 2 and 3: Pinned (chats and projects, collapsible), Recents limited by `interface.sidebar_recents` with View all, the row menu shared with the Recents screen, kind icons, the translucent fixed foot with the first-name initial and New chat, the top New chat row and the foot's sign-out removed, and the Recents screen with its … menu (Select chats, All, Pinned, Archived). On screen, Star becomes Pin. Not the chat's own header menu (P10-15) and not Settings (P10-16).
Proof: Web tests for the recents limit, the Pinned group's contents, the initial (first letter of the first name), and the Recents views; screenshots on a stand-in Keystone at phone and desktop widths, light and dark; verify green.

See `docs/plan/SPEC-menus-and-settings.md` for the gap list and the shared contract, `docs/plan/PLAN.md` for the intent, and `docs/plan/PARALLEL.md` for lanes and gates. The owner's screenshots are reference for layout and behaviour only; Keystone keeps its own look (`design/README.md`).

## Plan

Branch `interface/p10-14-side-menu-and-recents-b`, cut from `reboot` at 11f41d1 (a first attempt was stopped before it committed; its plan and its `archiveCalls.ts` were reused). Screens only; the server half of archive and project pins is P10-13's, built in parallel against the spec's contract.

- `web/app/src/archiveCalls.ts`, byte for byte as the spec gives it, never changed here.
- `web/app/src/sideMenuRules.ts`, no imports, tested in `test/sideMenuRules.test.ts`: the first-name initial, the recents limit, Pinned and Recents, a chat's kind, the "New · 14 minutes ago" line, unread, the opening lines of the last reply, and the Recents views as table filters.
- `web/app/src/RowMenu.tsx`: one row menu for the side menu and the Recents screen.
- `web/app/src/SideMenu.tsx` and `side-menu.css`: Pinned, Recents with View all, kinds and dots, and the floating foot.
- `web/app/src/seen.ts`: what this browser has seen of each chat.
- `Shell.tsx`, sidebar part only; `Projects.tsx`: `SidebarProjects` leaves out pinned projects.
- `ManageChats.tsx` becomes the Recents screen.
- The setting `interface.sidebar_recents` with a "Side menu" heading in `settingsView.ts`.

## Result

Built on November 29, 2026; provisional on the owner's look on his phone, and on P10-13 for archive and pinned projects to work end to end.

- **Side menu** (`SideMenu.tsx`, `side-menu.css`): the places; Pinned, folding, its state in the browser, with pinned projects (a chevron, a menu with Open and Unpin) and pinned chats; Projects without the pinned ones; Recents limited by `interface.sidebar_recents` (person, 10, read between 0 and 50) and View all ›; a kind icon and an answering ring or unread dot on each chat row; a … on hover or focus, a long press or a right-click for the row menu; and a translucent sticky foot with the first-name initial (Settings) and a copper New chat pill. Removed: the top New chat row, STARRED, the thirty recents and "All chats", and the foot's name, settings icon and sign-out button.
- **Row menu** (`RowMenu.tsx`): a card with the kind, the title and the last reply's opening lines, then Pin, Rename, Share, Add to project, Archive, Delete; each step in place with Back. Used by both lists.
- **Recents** (`ManageChats.tsx`, `manage-chats.css`): rows with the kind, the title, "New · 14 minutes ago", the project, the dot and the row's …; a … menu with Select chats and All, Pinned, Archived (checked); search kept; chips and sort on a wide screen, behind the … on a phone; Archive beside Delete when selecting; the Archived view with Unarchive and Delete on each row.
- **Unread** (`seen.ts`), kept in the browser only.
- Decisions 0965 to 0969; `web.md`'s "The side menu and Recents"; 12 web tests in `test/sideMenuRules.test.ts`.
- Seen on a stand-in Keystone on port 7962 with the test tenant and invented chats, at 1280 by 800 and 390 by 844, light and dark. Before P10-13 the server refuses archiving, and the screens say "This Keystone's server does not keep archived chats yet."
