# 0822. The last known position is one row, replaced by each reading; each answer is kept beside its call

November 28, 2026 · decided in P10-08

## The question

The spec keeps the last known position for runs with no page, and each answer beside the message it served, as `message_locations` keeps a composer's. Where, how long, what counts as a reading, and what is "the message it served" for a tool?

## The decision

- **`location_last`**, one row in the person's database: the rounded position, its decimals, when it was read. Each reading replaces it: `get_location`'s answer from the page, and a position the person sent with a message from the composer, which is a reading like any other (`keepTapped`, one added line in `keepLocation`).
- **Removed after `location.keep_for`** (6h, the person's own, 0s keeps none, at most 720h): passed over and deleted whenever it is read, and by a sweep of every person every `location.sweep_every` (10m, the install's, read at start), so a position nobody asks for again does not stay.
- **`location_answers`**: each position with coordinates `get_location` gave, keyed by the turn and the tool call it answered, with its source. The call is what the tool served: its result goes in the next message as a `tool_result` with that call's id, so the row is found from the message, and it goes with the turn and its chat.
- A home place given only by its name, and "no position known", keep no row.

## Why

- One row is all the fallback needs, and less kept is less to lose. A history of positions would be tracking, which the brief leaves out.
- A tool runs before the message that carries its result is written, so the call, not a message id, is the key it can know; the call's id is in that message.
- A sweep beside the read keeps the promise "removed after", not only "not used after".

## What it costs

- A composer tap now leaves a last known position for up to six hours, which P10-06 did not keep. Settings can set `location.keep_for` to 0s.
- The sweep opens every person's database every ten minutes, one statement each.
