# 0978. The theme is chosen on the home's tiles, drawn from each theme's own tokens, and General no longer lists it

November 29, 2026 · decided in P10-16

## The question

The theme was in two places in Settings: the Appearance tab's switch and the `appearance.theme` row on General. The spec moves it to an Appearance group on the home, with three tiles, each a small drawing of the app in that theme, and removes both. How does a tile choose and keep the theme, how does a Light tile look light on a dark page, and what does General do with the setting?

## The decision

- **A tile calls the same function the switch called**, App's `chooseTheme`, passed to Settings as `onTheme`: the page wears the choice at once, the browser keeps it, and it is stored as the person's `appearance.theme` (decision 0192 is unchanged). The tiles are a `radiogroup` of three `radio` buttons, as `ThemeSwitch` is.
- **Each tile is drawn from its own theme's tokens.** The build's token plugin (`web/app/vite.config.ts`) now also writes every token of each theme under the theme's name, `--light-page`, `--dark-ink` and so on, beside the page's own `--page` and `--ink`. A tile's window, its two lines and its copper dot use those, so the Light tile is limestone and the Dark tile basalt whatever the page wears. System is the two split corner to corner. The chosen tile has a 2-pixel `--accent` outline and its word in `--accent`.
- **General leaves `appearance.theme` out.** `settingsHome.ts` lists the keys the home holds (`notOnGeneral`), and General shows every other setting. General's code that kept its theme row in step with the page, and the `onThemeKept` prop that served it, are removed.
- `ThemeSwitch` stays where it was used outside Settings: sign-in, setup and the admin's pages.

## Why

- One place for one choice, and the same path to keep it, so nothing about the theme's storage or sign-in behaviour changes.
- Tokens are the one source of every colour; a second set of names keeps the drawings honest without a colour written by hand.

## What it costs

- The token stylesheet is about twice as long (36 more variables).
- A person who searched General for "theme" no longer finds it there; the home is one step back.
