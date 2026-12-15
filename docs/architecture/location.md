# Location when the agent needs it

Folders: `internal/turn` (`getlocation.go`, `locationroutes.go`), `internal/tools/approval` (`DefaultFor`), the migration `internal/tenant/migrations/20261128T171500_location_on_demand.sql`, and the page's side in `web/app/src` (`locationAsk.ts`, `LocationRequests.ts`, `LocationApproval.tsx`, `LocationAccess.tsx`)

An agent that needs to know where the person is, for the weather, sunrise or what is nearby, calls the built-in tool `get_location`. The first time, the person is asked once, on a card in the chat: allow for my account, allow this time, or don't allow. Once allowed for the account, the agent gets the position whenever it needs it, with no tap and no question. The person can change the answer at any time in Settings → General → Location. Work with no page open uses the last position Keystone knew, if it is recent, then the person's home place.

Built in P10-08, from `docs/briefs/location-on-demand.md` and `docs/plan/SPEC-location.md`. It changes P10-06 ([web.md](web.md) and [turns.md](turns.md), "Location per message"): the composer's per-message control is hidden by default. Decisions [0820](decisions/0820-get-location-asks-first-by-one-exception-in-the-default.md) to [0826](decisions/0826-what-of-0600-to-0603-still-holds.md). Provisional on the owner's three assumed answers (see "Provisional").

## The tool

`get_location`, in the server's registry, added in `app.Tools` by `turn.AddLocationTool`. No input. `ReadOnly` and `Inside`: it changes nothing, and its result is what Keystone keeps for the person, so it marks no chat as having read outside content. It is recorded before and after in the audit log, as every tool call is ([tool-loop.md](tool-loop.md)).

It answers in words for the model, with the rounded latitude and longitude, how far they were rounded, and where they came from:

| Source | The model reads |
| --- | --- |
| `now` | "The person's approximate location: 12.35, -45.68 (rounded to about 1 km), read from their device just now." |
| `last known` | "… (rounded to about 1 km), the last position Keystone knew, read about 2 hours ago. Their position now is not known: no page of theirs has this chat open." |
| `home`, as coordinates | "The person's home place, as they set it: 12.35, -45.68 (rounded to about 1 km). Their position now is not known: …" |
| `home`, as a name | "The person's home place, as they set it: Harbourtown. Their position now is not known: …" |
| none | "No position is known: …, Keystone knows no recent position, and no home place is set. If the answer depends on where the person is, ask them." |

The clause after "not known" says why: no page has the chat open, the device did not answer within the wait, the device gave none (with the browser's words), the call was stopped, or the run has no page at all. No reverse geocoding and no outside service.

## The approval for the account

`approval.DefaultFor(tool, readOnly)` is `approval.Default` with one exception: `get_location` asks until the person sets a policy, although it only reads. `Decide` uses it for a call with no stored policy, and `GET /api/v1/tools` gives it as the tool's `default` (decision [0820](decisions/0820-get-location-asks-first-by-one-exception-in-the-default.md)). A small change of its own in the agents lane's package: it is stricter and never weaker, and the package still imports nothing of Keystone's.

The card asks "Asking because an agent reads your location only once you allow it." Its three answers (`LocationApproval.tsx`):

| Answer | What it does |
| --- | --- |
| **Allow for my account** (the accent button) | `PUT /api/v1/tools/get_location/policy` `{"policy":"always"}`, then approves this call |
| **Allow this time** | Approves this call; nothing is stored |
| **Don't allow** | Declines this call: the model reads that the person declined, and no page is asked |

No new approval route: the answer for the account is the policy, set through the route that sets every policy, and both calls are in the audit log (decision [0824](decisions/0824-allow-for-my-account-is-the-policy-route-then-the-approval.md)).

**Settings → General → Location** shows the same choice as one control at the top of the Location group, "Agents may use my location": **Allowed** (`always`), **Ask first** (`ask`), **Off** (`never`, so the tool is not offered and a call is refused), with a line under it saying what each means (`LocationAccess.tsx`). The Approvals screen lists `get_location` too, with its default `ask`.

## How the position is read

1. The tool sends the page a `location_request` event on the turn's stream, pending.
2. The page (`LocationRequests.ts`) waits `settleMs` (300 ms), and if no later event settled the request, asks the browser once with `askPosition` (`location.ts`), at low accuracy, with no cached position, rounded to the request's `decimals`. The browser asks its own permission the first time on that device (decision 0602).
3. The page answers with `POST /api/v1/chats/{id}/turns/{turn}/location`, carrying the request's id, and the position or the browser's problem. The server rounds again to the person's `location.decimals`.
4. The tool sends the event again, settled: `answered`, `refused`, `timed_out` or `stopped`.
5. With no page following the turn, no answer within `location.timeout`, or a page that gave none: the last known position if younger than `location.keep_for`, then the home place, then "no position known".

**A page is open** when a stream of the turn is being read: `Runner.stream` counts its readers for the turn (`Runner.reading`). A run nobody follows, such as a scheduled run, a background task or a sub-agent, has none, so `get_location` goes straight to step 5 and never waits. A person who opens the chat of such a run while it works is following it, and their page is asked like any other (decision [0821](decisions/0821-the-page-is-asked-on-the-turns-stream-and-a-run-nobody-follows-never-waits.md)).

**How the tool reaches its turn.** `runPlanned` gives each tool call's context the turn it runs in (`Runner.withLocating`). Outside a turn, as in a check that runs a registry by itself, `get_location` answers from the fallbacks alone.

**A replay never asks.** A stream read again from its first event after a reload brings a request's pending and settled events in the same moment, so the page passes over a request that a later event settled, one it has taken, and one long past its wait (`shouldAnswer`: the wait plus a minute for a phone's clock). The server refuses a late answer with 409 anyway.

### The `location_request` event

Added to the turn's stream. No existing event changed.

| Field | Meaning |
| --- | --- |
| `id` | The request's id, for the answer route. |
| `turn_id`, `chat_id`, `call_id` | The turn, the chat, and the `get_location` call that asks. |
| `decimals` | How many decimal places the page rounds to: `location.decimals`. |
| `timeout_ms` | How long the tool waits for the answer: `location.timeout`, cut to the call's own time limit; 0 waits as long as the call may run. |
| `status` | `pending`, then `answered`, `refused`, `timed_out` or `stopped`. |
| `asked` | When. |

It never holds a position. A turn's stream for a call on the open page, allowed for the account:

    … tool_call → message (the reply, with its calls) → usage → location_request (pending) → location_request (answered) → tool_result → message (the results) → start …

and for a new person, with `approval (pending) → approval (approved)` before the first `location_request`.

### The route

| Route | What it does |
| --- | --- |
| `POST /api/v1/chats/{id}/turns/{turn}/location` | `LocationAnswer`: `{"request", "latitude", "longitude"}`, already rounded by the page, or `{"request", "problem"}`. Rounded again to `location.decimals` and handed to the call that waits. Answers with the `LocationRequest`, status `answered` or `refused`. |

| Code | Status | Meaning |
| --- | --- | --- |
| `not_found` | 404 | No such chat or turn in this person's record (fixed rule 1: another person's ids find nothing). |
| `bad_request` | 400 | No `request`; a latitude without a longitude; neither a position nor a problem; a position past ±90 or ±180. |
| `not_waiting` | 409 | No request of that id waits: it was answered, or its wait ended. |

The waits are in memory (`Runner.places`): a restart ends a turn that was waiting, and its request with it.

## What is kept

In the person's database, encrypted at rest with the rest of it ([encryption.md](encryption.md)):

| Table | Holds |
| --- | --- |
| `location_last` | One row: the last known position, rounded, its decimals and when it was read. Replaced by each new reading, `get_location`'s answer from the page or a position sent with a message from the composer. Passed over and removed once older than `location.keep_for`, whenever it is read, and by a sweep every `location.sweep_every` (`Runner.SweepLocations`, started by the server). With `location.keep_for` at 0s nothing is kept. |
| `location_answers` | Each position with coordinates `get_location` gave, beside the turn and the call it answered: its source, the rounded position, its decimals, when it was read. The rows go with the turn, and so with its chat (decision [0822](decisions/0822-the-last-known-position-is-one-row-and-each-answer-is-kept-beside-its-call.md)). |

**The memory pass never sees a position.** It reads the person's message and the reply as text, never a tool's result; and since a model may write the position into its reply, `exchange` takes every position the turn's calls read out of the reply first (`withoutPositions`: each coordinate as written with its decimals, as Go writes it, and without its sign, the longest first), so the pass reads "[a position]" (decision [0825](decisions/0825-the-memory-pass-reads-the-reply-with-the-positions-taken-out.md)).

## The home place

The home place is the weather connector's setting `weather.home` (P7-11), read when the registry has it: "latitude, longitude" gives coordinates, rounded to `location.decimals`; anything else is given to the model as the place's name. Until P7-11 adds the setting, there is no home place, and the fallback after the last known position is "no position known" (decision [0823](decisions/0823-the-home-place-is-weather-home-read-when-the-registry-has-it.md)).

## For other lanes

| Name | What it is |
| --- | --- |
| `turn.ToolGetLocation` | `"get_location"`. |
| `turn.PersonPosition(ctx, tools.Input) (turn.Position, error)` | The position as `get_location` finds it, for a tool of another lane that needs it, such as the weather connector (P7-11). It keeps to `get_location`'s policy: with `always`, the page that follows the turn is asked as the tool asks it (when called from inside a turn's tool call), then the fallbacks; with anything else, only the home place, since nobody was asked. Its read is inside the calling tool's own recorded call, and is kept beside that call. |
| `turn.Position` | `Known`, `Latitude`, `Longitude`, `Decimals`, `Coordinates`, `Source` (`now`, `last known`, `home`), `ReadAt`, `Place`, `Why`; `Words()` is the tool's result. |
| `turn.EventLocationRequest`, `turn.LocationRequest`, `turn.LocationAnswer`, `turn.LocationRoutes` | The event, its data, the route's body, and the route. |
| `turn.KeyLocationKeepFor`, `KeyLocationComposerControl`, `KeyLocationSweepEvery`, `KeyWeatherHome` | The settings' keys. |

## On the screen

| Part | File | What it does |
| --- | --- | --- |
| The pure part | `src/locationAsk.ts` | The event's shape and its listeners (`onLocationRequest`, `tellLocationRequest`, which `api.ts` calls for each `location_request`), `shouldAnswer`, the browser's wait (a second less than the server's), the answer's body, the card's three answers and what each does, the Location control's three choices and their lines, and `composerControlOn`. No imports, tested by `test/locationAsk.test.ts` (`npm test`). |
| The answer | `src/LocationRequests.ts` | Imported by `Chat.tsx`. Answers a pending request with `askPosition`, once, after `shouldAnswer`; nothing else here asks the browser. |
| The card | `src/LocationApproval.tsx` | `get_location`'s approval card, drawn by `Approval.tsx` in place of the two-answer card, in its look (`approval.css`): "Use your location", the reason, a sentence on what is read and how it is rounded, and the three answers. Answered, it says so in a line. |
| Settings | `src/LocationAccess.tsx` | The row at the top of General's Location group, drawn by `GeneralSettings.tsx`. `location.sweep_every` is the install's and goes under "The server" (`settingsView.ts`), so the Location group holds only a person's own. |
| The composer | `src/LocationControl.tsx` | P10-06's control, drawn only when `location.share` and `location.composer_control` are both on. |

## Settings

In `settings/location.json`, beside P10-06's `location.share`, `location.decimals`, `location.timeout` and `location.line`, which stay as they are (`location.decimals` and `location.timeout` now also govern `get_location`).

| Key | Type | Default | Scope | Meaning |
| --- | --- | --- | --- | --- |
| `location.keep_for` | duration | 6h | tenant | How long the last known position is kept and used; 0s keeps none; at most 720h. |
| `location.composer_control` | bool | false | tenant | Whether the composer draws its per-message control. |
| `location.sweep_every` | duration | 10m | install, restart | How often the sweep removes last known positions older than each person's `location.keep_for`; 1m to 24h. |

## Checked by

- `go test ./internal/tools/approval` (`location_test.go`): `get_location` asks with no policy, runs with always and no approval, is refused with never; no other tool's default changed.
- `go test ./internal/turn` (`getlocation_test.go`, with the real HTTP server, the fake provider and a stand-in page):
  - **a new person**: the first call shows the card; "Allow for my account" stores `always`; the next call, in another chat, reads the position with no card; `GET /tools` gives `default` `ask`;
  - "Allow this time" stores nothing; "Don't allow" refuses, asks no page, and is recorded as refused; Settings off is not offered and refused; Settings allowed runs with no card;
  - **the rounding**: a page that sent six decimals with `location.decimals` at 1 is rounded by the server; the event told the page 1; the audit log, `location_last` and `location_answers` hold the rounded position only;
  - **the fallbacks in order**: no answer in time and nothing known; a browser's refusal and a home place by name; a home place as coordinates, rounded; a young last known position before the home place; one older than `location.keep_for` passed over and removed;
  - **a run with no page** (`Runner.Send`, as a scheduled run starts one) never waits, with `location.timeout` at 30s, and sends no request;
  - **the expiry**: the sweep removes a position only once older than `location.keep_for`; 0s keeps none;
  - **every read is recorded**, rounded, and the memory pass reads "[a position]" for the coordinates the model wrote into its reply;
  - **the route**: another person's answer is 404; out of range, half a position and an empty answer are 400; an unknown request and a second answer are 409;
  - `PersonPosition` gives only the home place without `always`, and the last known position with it.
- `npm test` in `web/app` (`test/locationAsk.test.ts`, 7 tests).
- `verify`: lines added to the standing check `location` (`tools/verify/locationdemand.go`, called from `checkLocation`): on the real server with the server's own tools, a new person is asked once and the next call is not, the page's position is rounded, "Don't allow" asks no page, a turn no page follows answers from the last known position at once with `location.timeout` at 60s, an expired position is not used and is gone, every read is in the audit log rounded and the exact position nowhere, the other person cannot answer and holds nothing; from the source, `askPosition` is called in two places only (the composer's tap and the answer after `shouldAnswer`), the composer's control is behind `location.composer_control`, the memory pass takes the positions out, `get_location` asks by default; the three settings as the spec has them; the Node tests. It was seen to fail when `get_location` was taken out of `askFirst`.

## Provisional

On the owner's three assumed answers (`docs/briefs/location-on-demand.md`):

- **A new person starts on "ask"**, and the card's "Allow for my account" sets the tool to always. If he wants it allowed from the start, `get_location` comes out of `askFirst`.
- **With no page open**, the last position younger than `location.keep_for` (6 hours), then `weather.home`, then none.
- **The composer's per-message control is hidden** by default (`location.composer_control` off).

Also provisional: the card's third answer and the Settings row have no mockup and are built from the tokens; the words are a first draft; no real phone or real position was used.

## Not here yet

- `weather.home` itself, which P7-11 adds; until then there is no home place.
- Following the position in the background, which the brief leaves out: a position is read only when a tool asks.
- A card that waits across chats, and a page that is not the chat's: only a page that follows the turn is asked.
