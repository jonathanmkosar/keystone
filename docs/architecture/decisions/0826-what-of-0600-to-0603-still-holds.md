# 0826. What of decisions 0600 to 0603 still holds

November 28, 2026 · decided in P10-08

## The question

P10-06 sent the position with one message, on a tap (decisions 0600 to 0603). P10-08 lets the agent read it through a tool under one approval for the account, and hides the composer's control by default. Which parts of the four decisions still hold, and which are changed?

## The decision

- **0600 (a field of the send body, kept beside its message) holds** for a message sent with the composer's control: the field, the server's rounding and refusals, `message_locations`, `Message.location`. `get_location` does not use the field: its position is a tool result, rounded by the page and again by the server, and kept beside the call in `location_answers` (decision 0822). "The memory pass never sees a position" holds for both, by decision 0825.
- **0601 (one line before the person's words, written once) holds** for a located message alone. `get_location` adds no line to any message; the model reads its result in the tool's result, which goes in the history as every result does, so the standing start and the history cache as before.
- **0602 (a second `Permissions-Policy` line, `geolocation=(self)`) holds** unchanged: both ways of reading are pages of Keystone's own origin.
- **0603 (asked on a tap, once, at low accuracy, rounded in the page) is changed in one part**: the browser is asked on a tap of the composer's control, or on a pending `location_request` from `get_location`, which runs only under the person's policy (`always`, or their answer on the card). Still once per ask, at low accuracy, with no cached position and no watch, rounded in the page before anything holds it, through `askPosition` alone. The standing check now allows exactly two callers, the tap and the answer after `shouldAnswer`.
- **0603's "behind a switch" is extended**: the control is drawn only when `location.share` and `location.composer_control` are both on; the latter is off as shipped, the owner's assumed answer. `location.share` off still makes the server refuse a located message.

## Why

- Each part of 0600 to 0603 that is about the per-message path is still true of it; the control is hidden, not removed, so a person who wants it switches it back on.
- The one thing that changed is when the browser may be asked, and the person's allowance for the account takes the place of the tap as their consent.

## What it costs

- Two ways to share a position, with two places it is kept. The composer's way stays in the code behind a switch that is off.
