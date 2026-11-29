# P10-16. Settings as grouped lists, with Appearance tiles and Sign out

Status: todo
Lane: interface
Depends on: P10-07
Owner gate: None. The owner's look on his phone.
Built without the gate: Everything.
Scope: The spec's section 5: the Settings home as rounded groups of rows with icons and chevrons, each screen opened with a back arrow (a left column on a wide screen), the Appearance group with Light, Dark and System tiles, the Appearance tab and General's duplicate theme removed, and a red Sign out row at the bottom (the side menu's sign-out is removed by P10-14). Every existing settings screen keeps its route and its content.
Proof: Web tests for the groups and their rows, the theme tiles, and Sign out calling the same sign-out as before; screenshots at phone and desktop widths, light and dark; verify green.

See `docs/plan/SPEC-menus-and-settings.md` for the gap list and the shared contract, `docs/plan/PLAN.md` for the intent, and `docs/plan/PARALLEL.md` for lanes and gates. The owner's screenshots are reference for layout and behaviour only; Keystone keeps its own look (`design/README.md`).
