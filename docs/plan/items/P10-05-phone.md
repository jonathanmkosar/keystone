# P10-05. Phone layouts and access

Status: doing (interface)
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

What is left is whatever the table under "What was seen" does not yet mark as looked at.
