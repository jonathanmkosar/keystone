# 0965. The side menu's foot floats over the list, with the initial and New chat

November 29, 2026 · decided in P10-14

## The question

The owner asked for the first-name initial at the bottom of the side menu with a New chat button beside it, translucent, and fixed as the menu scrolls. How is it built, and what goes from the old foot and the top of the menu?

## The decision

- **The foot is `position: sticky; bottom: 0`** inside the menu's own scroll, its sides stretched to the menu's edges, with `--sunk` at 72 % and a backdrop blur. The list scrolls beneath it and shows through, softened. The menu has no bottom padding, so the foot sits on its edge; the foot keeps the phone's safe area.
- **A round button with one letter**, the first letter or digit of the first word of the person's name (`firstInitial`), on the soft accent, opens Settings. Its name for a screen reader is "Settings for" and the person's name.
- **New chat is a copper pill beside it**, the theme's button colours, not a white pill.
- **Gone**: the New chat row at the top, the person's name, the settings icon and the sign-out button. Sign out goes to Settings (P10-16). `Shell`'s `onSignOut` prop stays, unused, so App.tsx is not changed by two items.

## Why

- Sticky keeps the foot in the menu's flow: nothing is hidden under it when the list is scrolled to its end, and no height has to be measured.
- One letter is what the owner asked for. Two initials, as before, read as a monogram, not as "you".
- Copper is Keystone's call to act; the reference app's white pill is its own look.

## What it costs

- Browsers without `backdrop-filter` show the foot as a plain translucent band.
- On a desktop New chat is one row lower on the screen than it was, at the foot, not the top.
