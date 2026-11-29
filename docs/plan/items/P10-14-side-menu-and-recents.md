# P10-14. The side menu and the Recents screen

Status: todo
Lane: interface
Depends on: P10-07
Owner gate: None. The owner's look on his phone.
Built without the gate: Everything; archive and project pins are built against the spec's contract (P10-13, in parallel).
Scope: The spec's sections 1, 2 and 3: Pinned (chats and projects, collapsible), Recents limited by `interface.sidebar_recents` with View all, the row menu shared with the Recents screen, kind icons, the translucent fixed foot with the first-name initial and New chat, the top New chat row and the foot's sign-out removed, and the Recents screen with its … menu (Select chats, All, Pinned, Archived). On screen, Star becomes Pin. Not the chat's own header menu (P10-15) and not Settings (P10-16).
Proof: Web tests for the recents limit, the Pinned group's contents, the initial (first letter of the first name), and the Recents views; screenshots on a stand-in Keystone at phone and desktop widths, light and dark; verify green.

See `docs/plan/SPEC-menus-and-settings.md` for the gap list and the shared contract, `docs/plan/PLAN.md` for the intent, and `docs/plan/PARALLEL.md` for lanes and gates. The owner's screenshots are reference for layout and behaviour only; Keystone keeps its own look (`design/README.md`).
