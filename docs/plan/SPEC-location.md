# Spec: location when the agent needs it

Written from `docs/briefs/location-on-demand.md`. The item is P10-08. It changes P10-06 (decisions 0600 to 0603): the position no longer waits for a tap on each message.

## The tool

`get_location`: a built-in tool, read only, with no input. It answers with the person's rounded latitude and longitude, how far it was rounded, and where the answer came from (`now`, `last known` with its age, or `home`), or that no position is known.

- Its result is inside content: it holds only what Keystone keeps for the person.
- It is recorded before and after in the audit log, as every tool call is.

## The approval for the account

- `get_location`'s default policy is `ask`, not the `always` a read-only tool gets (`approval.Default` gains this one exception, in a decision record).
- Its approval card has three answers: **Allow for my account**, which stores the policy `always` for `get_location`; **Allow this time**; and **Don't allow**.
- Settings → General → Location shows the same choice as one control: allowed, ask, or off (off stores `never`). The approvals screen lists the tool too.

## How the position is read

1. The tool sends the open page a `location_request` event on the turn's stream.
2. The page asks the browser for the position. The browser asks its own permission the first time on that device (decision 0602). The page rounds the position to `location.decimals` (decision 0603).
3. The page answers with `POST /api/v1/chats/{id}/turns/{turn}/location`, carrying the request's id. The server rounds again (decision 0600).
4. With no answer within `location.timeout`, or no page open, the tool answers with the last known position if it is younger than `location.keep_for`, then the person's `weather.home`, then "no position known".

A run with no page, such as a scheduled run, a background task or a sub-agent, goes straight to step 4 and never waits.

## What is kept

- The last known position: one row in the person's database, rounded, with when it was read. It is encrypted at rest with the rest of their data (P15-06). It is replaced by each new reading and removed after `location.keep_for`.
- Each answer is kept beside the message it served, as `message_locations` already keeps one (decision 0600).
- The memory pass never sees a position (decision 0600 stands).

## The composer

The per-message control stays in the code behind `location.composer_control`, off by default. A person who wants it back switches it on.

## Settings

| Key | Type | Default | Scope |
| --- | --- | --- | --- |
| `location.keep_for` | duration | 6h | tenant |
| `location.composer_control` | bool | false | tenant |

`location.decimals`, `location.timeout` and `location.line` stay as they are.

## Proof

- A new person: the first `get_location` shows the card. "Allow for my account" stores `always`, and the next call reads the position with no card. "Don't allow" refuses it; Settings can change it.
- With the policy `always`, a turn on the open page gets a position rounded to `location.decimals` by the page and again by the server.
- With no page, or no answer in time: the last known position if it is young enough, then `weather.home`, then "no position known". A scheduled run never waits.
- The last known position expires after `location.keep_for`.
- Every read is in the audit log. The memory pass never sees a position.
