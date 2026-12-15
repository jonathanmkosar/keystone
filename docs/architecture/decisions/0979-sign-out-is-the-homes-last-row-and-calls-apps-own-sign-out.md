# 0979. Sign out is the home's last row and calls App's own sign-out

November 29, 2026 · decided in P10-16

## The question

The spec adds a red Sign out row at the bottom of the Settings home and removes the sidebar's sign-out button. P10-14, built at the same time, owns the sidebar. How does the row sign out, and what happens to the button meanwhile?

## The decision

- **The row calls App's `leave`**, the function the sidebar's button calls: it asks the server to end the session and then asks again who is signed in, which shows the sign-in screen. Settings takes it as a new prop, `onSignOut`, beside `onSignedOut` (which only re-checks the session when a call finds it ended).
- **It is a group of its own, last on the home**, after Activity, in `--err` red with the sign-out icon. It signs out at once with no question, as the sidebar's button does.
- **The sidebar is left alone.** P10-14 removes its button; until then both sign out the same way.

## Why

- One sign-out, so the row cannot drift from what the button did.
- The reference app's Settings ends with it, apart from the rest, so it is not hit by mistake while scrolling a group.

## What it costs

- Until P10-14 is merged there are two ways to sign out.
