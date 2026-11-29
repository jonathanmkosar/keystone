# 0976. The home's rows are data, held to the routes by a test, and a row waits for its screen

November 29, 2026 · decided in P10-16

## The question

The spec names the rows of each group, including "Voice and dictation where built". There is no Voice and dictation screen: dictation's settings are on General, under Dictation. Where do the groups live, and how is a row kept from pointing at nothing, or a screen from having no row?

## The decision

- **The groups are data** in `web/app/src/settingsHome.ts`, which imports nothing: each group's name, its rows (path, words, icon) and the grey line under it.
- **A row shows only when its screen is built.** `builtScreens` lists the paths `Settings.tsx` has a screen route for; `homeGroups()` leaves out a row whose path is not in it. Voice and dictation is written in the App group with the path `voice`, so it appears in its place the day a `voice` route and the path in `builtScreens` are added, and not before.
- **A test holds the two to each other.** `web/app/test/settingsHome.test.ts` reads `Settings.tsx` and fails when a screen route has no entry in `builtScreens`, an entry has no route, a row's icon is not in `Icon.tsx`, or one of the old addresses loses its route.

## Why

- A row that opens nothing, or a screen no row reaches, is the easiest mistake to make when a screen is added, and Node's test runner cannot draw React to catch it.
- Writing Voice and dictation now, behind the check, keeps the spec's order without inventing a screen the item does not ask for.

## What it costs

- Adding a screen means three edits: the route, `builtScreens`, and a row. The test names whichever is missing.
