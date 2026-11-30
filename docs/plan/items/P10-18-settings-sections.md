# P10-18. Settings in short sections, with everyday rows first and one search

Status: provisional: waits on the owner's look, on a computer and on his phone
Lane: interface
Depends on: P11-04, P10-16
Owner gate: None. The direction was approved from mockups on November 29, 2026; the owner's look at the built screens.
Built without the gate: Everything.
Scope: The owner's ask of November 29, 2026: Settings › General scrolls forever, one page of about 15,000 pixels with thirty groups. He approved a redesign combining two ideas, drawn in five mockups (now `design/screens/Settings*.html`, drafts): a sidebar of about ten sections in four groups, each section a short page of its everyday settings with the rest folded behind "Advanced · N settings"; one search across every setting, results changeable in place, matching words lit, a count for each section in the sidebar; an All / Changed switch on each section and a What you changed view with Reset each and Reset all after one confirmation; a drill-down on a phone. The existing top-level screens and General's groups become the sections; the dedicated pages stay and are opened from their section; General goes away and its old addresses go somewhere sensible. "Set for the whole install" and "Fixed rules" become read-only information at the foot of System and limits.
Proof: Go tests for the registry's tier and the route's; web tests for the sections, the tiers, the search, what changed, the routes and the layout; verify green; the screens seen at 1280 and 375 pixels in light and dark against a stand-in server as the test tenant.

See `docs/plan/PLAN.md` for the intent and `docs/plan/PARALLEL.md` for lanes and gates.

## Plan

Branch `interface/p10-18-settings-sections`, cut from `reboot` at 739a48f. Decision 0995, journal `docs/journal/2026-11-29-interface-021.md`.

1. **The registry**: `tier` on a setting, `"everyday"` or left out (advanced); only a `tenant` setting may be everyday (`settings.Validate`); `settings.TierOf`. The route's `Setting` carries `tier`. Twenty-four settings get `"tier": "everyday"`, a line added after their `scope`. A guard test holds the photo-size settings, when another lane adds them, to everyday for the two edges and advanced for the quality.
2. **The reckoning** (`settingsView.ts`, import-free): the eleven sections and four groups; each setting's section from its heading (new headings for approvals, photo size, weather, web, connectors, research, location, Auto, the default model and the turn's limits, and the interface); `sectionView`, `previewOf`, `searchSettings`, `hitCounts`, `hitLine`, `marked`, `changedSettings`, `changedCounts`, `changeOf`, `sectionOfScreen`, `backOf`, `generalTarget`.
3. **The screens**: `Settings.tsx` (the sidebar with the search, `/`, What you changed and the sections; the routes; the sections' own parts), `SettingsSections.tsx` (a section, the results, What you changed), `SettingRow.tsx` (General's row, moved, with a crumb, a tag, lit words and a choice picked in the row), `settings-home.css`, `settings-sections.css`.
4. **Old addresses**: `/settings/general` to the section its anchor names; `/settings/appearance` is the Appearance section; the links that named General point at the sections.
5. **Proof and write-up**: `test/settingsSections.test.ts`, `test/settingsHome.test.ts` rewritten, the `settings at a glance` check pointed at the new files and running all three test files, the OpenAPI document, `web/dist`, `docs/architecture/settings-screens.md`, `settings.md`, `web.md`, decision 0995, the mockups in `design/screens/`, the journal, `STATE.md`.

Left out: the photo-size settings themselves (another lane's, `settings/uploads.json`); the side menu and the composer (other changes in flight); `/` outside Settings.

## Result

Built, November 29, 2026, on `interface/p10-18-settings-sections`. Journal `docs/journal/2026-11-29-interface-021.md`, decision 0995, "Sections, search and What you changed" in `docs/architecture/settings-screens.md`, the `tier` row in `settings.md`, "Settings in sections" in `web.md`.

- **The registry**: a `tier` field, everyday or advanced, refused on a setting a person cannot change; 24 settings are everyday, at most eight in a section; the route gives every setting's tier.
- **The sections**: You (Profile, Appearance), Chats (Chats and styles, Approvals, Models and thinking, Memory and knowledge), Agents (Tools, browser and research; Scheduled tasks; Connectors and web search), Activity (Usage and operations; System and limits). Each shows its own parts and pages, its everyday rows, then Advanced folded with a line on what is inside; System and limits ends with the install's settings and the fixed rules, read-only.
- **The search**: across names, short lines, descriptions, keys, headings and sections, Advanced and the install's included; the words lit; a line from the description when only it matched; changeable in place; counts in the sidebar and the rest faded; `/` on a computer.
- **What you changed**: the person's own settings that differ from their defaults, old → new, Reset each, Reset all after one question; an All / Changed switch on each section; counts in the sidebar.
- **Layout**: a fluid sidebar beside the section from 700 pixels of column, never sticky or full height; below that, and on a phone, the list of sections, then one section with a way back; 16-pixel text and 44-pixel targets on a phone, nothing wider than the screen.
- **Old addresses**: `/settings/general#…` to its section, `/settings/general` to the home; the links in Scheduled, the schedule form, Shared links and Usage that named General now name the section.
- **Proof**: `go test ./settings ./internal/settingsapi`; `npm test` (256 tests) and `npm run build`; `web/dist` rebuilt; seen against a stand-in Keystone on port 7968 as the test tenant at 1280 by 860 in light and dark and at 375 by 812 in dark and light; `go run ./tools/verify` green.
- **Provisional**: the owner's look; the section map and the everyday settings (owner table in `STATE.md`).
