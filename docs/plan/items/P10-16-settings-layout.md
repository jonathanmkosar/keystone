# P10-16. Settings as grouped lists, with Appearance tiles and Sign out

Status: provisional: waits on the owner's look on his phone
Lane: interface
Depends on: P10-07
Owner gate: None. The owner's look on his phone.
Built without the gate: Everything.
Scope: The spec's section 5: the Settings home as rounded groups of rows with icons and chevrons, each screen opened with a back arrow (a left column on a wide screen), the Appearance group with Light, Dark and System tiles, the Appearance tab and General's duplicate theme removed, and a red Sign out row at the bottom (the side menu's sign-out is removed by P10-14). Every existing settings screen keeps its route and its content.
Proof: Web tests for the groups and their rows, the theme tiles, and Sign out calling the same sign-out as before; screenshots at phone and desktop widths, light and dark; verify green.

See `docs/plan/SPEC-menus-and-settings.md` for the gap list and the shared contract, `docs/plan/PLAN.md` for the intent, and `docs/plan/PARALLEL.md` for lanes and gates. The owner's screenshots are reference for layout and behaviour only; Keystone keeps its own look (`design/README.md`).

## Plan

Branch `interface/p10-16-settings-layout-b`, cut from `reboot` at 11f41d1 (an earlier attempt, stopped by accident before anything was committed, was read and its sound parts reused). Decisions 0975 to 0979, journal `docs/journal/2026-11-29-interface-018.md`, `docs/architecture/settings-screens.md` extended.

1. **The home's words as data**, `web/app/src/settingsHome.ts`, no imports: the groups and their rows (name, icon, path, the grey line under each group), the three theme tiles, which screen a path is on, and the one setting General no longer shows (the theme).
2. **The home**, `Settings.tsx` and a new `settings-home.css`: rounded groups of rows (icon, name, a value or a chevron), the Appearance group with Light, Dark and System tiles drawn from the tokens (the chosen one outlined in copper), and a red Sign out row. A row opens its screen; the screen has a back arrow to the home. A container query puts the list in a left column beside the screen when there is room. The tab row and the Appearance screen go; `/settings/appearance` goes to `/settings`.
3. **General** drops the theme's row, which the tiles now hold, and the props that kept it in step.
4. **App.tsx** passes its sign-out to Settings as `onSignOut`. Shell's sign-out stays (P10-14 removes it).
5. **The tokens**: the build also writes each theme's tokens under a prefix (`--light-page`, `--dark-page`), so a tile draws the other theme without a colour written by hand.
6. **Proof**: `web/app/test/settingsHome.test.ts`, `npm test`, `npm run build`, `web/dist` rebuilt; screenshots at 390 by 844 and desktop, light and dark, on a stand-in Keystone on port 7964; `go run ./tools/verify`.

Left out: a Voice and dictation row, since there is no such screen (its settings are on General under Dictation); it appears in its place once one is built.

## Result

Built, November 29, 2026, on `interface/p10-16-settings-layout-b`. Journal `docs/journal/2026-11-29-interface-018.md`, decisions 0975 to 0979, "The home" in `docs/architecture/settings-screens.md`.

- `/settings` is a home of rounded groups: Account (Profile, Admin access), Appearance, Chats (Models and keys, Styles, Approvals, Web search), App (General, Connectors, Shared links), Activity (Usage, Operations), each row an icon, a name, a value or a chevron, with a grey line under each group. A row opens its screen with "‹ Settings" above it; with 920 pixels or more of column the home is a left column beside the screen, with the open row lit (decision 0975). Operations' row goes to `/operations` (decision 0977). The rows are data held to the routes by a test (decision 0976).
- The Appearance group's Light, Dark and System tiles, each a small window drawn from that theme's own tokens, the chosen one outlined in copper; a tile wears and keeps the theme through App's `chooseTheme`, as the switch did. The Appearance tab and General's theme row are gone; `/settings/appearance` goes to the home (decision 0978).
- A red Sign out row at the foot calls App's own `leave`, passed as the new prop `onSignOut` (decision 0979). The sidebar is untouched.
- Every old address under `/settings` still works, deep links included; an unknown one goes to the home.
- Proof: `web/app/test/settingsHome.test.ts` (15 tests); `npm test` and `npm run build`; `web/dist` rebuilt; on a stand-in Keystone on port 7964 at 390 by 844 and 1440 by 900, light and dark: the home, a screen with its back arrow, the lit row beside the list, a tile choosing and keeping the theme, `/settings/appearance` landing on the home, a deep link, and Sign out ending the session; `go run ./tools/verify` green.
- Provisional: the owner's look on his phone.
