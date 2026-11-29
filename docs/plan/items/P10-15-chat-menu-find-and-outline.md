# P10-15. The chat's menu, Find in chat and the outline

Status: todo
Lane: interface
Depends on: P10-07
Owner gate: None. The owner's look on his phone.
Built without the gate: Everything; Archive is built against the spec's contract (P10-13, in parallel).
Scope: The spec's section 4: one chat menu on desktop and phone (New chat, Pin, Find in chat, Conversation outline, Share, Rename, Hand off, Add to project or Move, Archive, Delete), Find in chat, the Conversation outline with its search, Star renamed Pin on the chat's screens, and a message's Pin relabelled Keep in context. Not the side menu (P10-14) and not Settings (P10-16).
Proof: Web tests for the find matching and stepping, the outline's narrowing, and the menu's items in each state (incognito, in a project, archived); screenshots at phone and desktop widths, light and dark; verify green.

See `docs/plan/SPEC-menus-and-settings.md` for the gap list and the shared contract, `docs/plan/PLAN.md` for the intent, and `docs/plan/PARALLEL.md` for lanes and gates. The owner's screenshots are reference for layout and behaviour only; Keystone keeps its own look (`design/README.md`).
