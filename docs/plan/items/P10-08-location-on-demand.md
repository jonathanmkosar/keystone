# P10-08. Location when the agent needs it

Status: provisional
Lane: chats + interface
Depends on: P4-03
Owner gate: The owner's three assumed answers in the brief (asked once; the last known position for 6 hours; the composer control hidden).
Built without the gate: Everything, behind settings, provisional on those answers.
Scope: The `get_location` tool with its `ask` default and three-answer card; Settings → General → Location; the `location_request` stream event and the page's answer route; the last known position kept and expired; the fallbacks for a run with no page; `location.keep_for` and `location.composer_control`. Contract first. Touches the agents lane's approval policy (`approval.Default`): say so in the journal. Changes P10-06; a decision record says which parts of 0600 to 0603 still hold.
Proof: Every line of the spec's proof.

See `docs/plan/SPEC-location.md` for the design this item delivers; `docs/plan/PLAN.md` for the intent; and `docs/plan/PARALLEL.md` for lanes and gates.

## Plan and result

### Plan (chats lane, November 28, 2026)

Branch `chats/p10-08-location-on-demand`, cut from `reboot` at 9ec7b0a. Built to the owner's three assumed answers in `docs/briefs/location-on-demand.md`, and provisional on them.

**The contract, first.**

- **The tool** `get_location`: built in, no input, `ReadOnly` and `Inside`. It answers in words for the model with the rounded latitude and longitude, how far they were rounded, and where they came from: `now`, `last known` with its age, or `home`; or that no position is known. It is registered in `app.Tools` by `turn.AddLocationTool`, and reaches the turn it runs in through its context, so outside a turn it answers from the fallbacks alone. Its two audit entries are every tool's.
- **The approval**: `approval.DefaultFor(tool, readOnly)` is `approval.Default` with one exception, `get_location`, which asks until the person sets a policy; `Decide` and the approvals list use it. A small change of its own in the agents lane's package, stricter, never weaker.
- **The card**: for `get_location`, three answers: **Allow for my account** (`PUT /tools/get_location/policy` `always`, then approve), **Allow this time** (approve), **Don't allow** (decline). No new approval route.
- **The event** `location_request` on the turn's stream: `{id, turn_id, chat_id, call_id, decimals, timeout_ms, status, asked}`, sent `pending` when the tool asks the page, and again `answered`, `refused`, `timed_out` or `stopped` when it is done. It never holds a position.
- **The route** `POST /api/v1/chats/{id}/turns/{turn}/location`, body `{"request", "latitude", "longitude"}` or `{"request", "problem"}`: 200 with what was taken, rounded again to `location.decimals`; 400 for a position out of range; 404 for no such turn; 409 `not_waiting` when no request of that id waits.
- **A page is open** when a stream of the turn is being read (counted in the runner). With none, or no answer within `location.timeout`, the tool goes to the fallbacks at once: the last known position if younger than `location.keep_for`, then `weather.home` (P7-11's setting, read when the registry has it: `lat, lon` gives coordinates, anything else is given as a place name), then "no position known".
- **Kept**: `location_last`, one row, the newest reading, rounded, with when it was read, replaced by each reading (a composer tap too) and removed after `location.keep_for` (on each read and by a sweep every `location.sweep_every`); `location_answers`, each answer with coordinates beside the turn and the call it served, going with the chat. The memory pass reads the reply with every position the turn read taken out.
- **Exported for other lanes**: `turn.ToolGetLocation`, `turn.PersonPosition(ctx, tools.Input)` (the position as `get_location` finds it, under its policy: `always` reads the page, anything else gives only the home place), `turn.Position`.
- **Settings** in `settings/location.json`: `location.keep_for` (duration, 6h, tenant), `location.composer_control` (bool, false, tenant), `location.sweep_every` (duration, 10m, install, restart).

**The screens.** `locationAsk.ts` (pure, no imports: the request's shape, when a page answers one, the card's three answers, the Location control's three choices and their words), `LocationRequests.ts` (answers a pending `location_request` with `askPosition`, never a replayed or settled one), `LocationApproval.tsx` (the three-answer card), `LocationAccess.tsx` (Settings → General → Location: allowed, ask, off). `LocationControl.tsx` draws the composer's control only when `location.composer_control` is on.

**The proof.** Go tests for every line of the spec's proof (`internal/turn/getlocation_test.go`, `internal/tools/approval/location_test.go`); Node tests (`web/app/test/locationAsk.test.ts`); lines added to the `location` standing check; a browser check on a server of its own.

**The write-up.** `docs/architecture/location.md` (new, with its `componentDocs` line and overview row), decisions 0820 onwards, journal chats-015, this item's status.

### Result (chats lane, November 28, 2026)

Provisional on the owner's three assumed answers (asked once, with "Allow for my account"; with no page, the last position for up to 6 hours, then `weather.home`; the composer's control hidden). Everything else is built and proven.

- **Built as planned**: `get_location` (`internal/turn/getlocation.go`), `ReadOnly` and `Inside`, in the server's registry; `approval.DefaultFor` with `get_location` its one exception, a small separate change in the agents lane's package (decision 0820); the three-answer card (`LocationApproval.tsx`, decision 0824); Settings → General → Location (`LocationAccess.tsx`); the `location_request` event and `POST /chats/{id}/turns/{turn}/location` (`locationroutes.go`), with a page counted as a reader of the turn's stream, so a run nobody follows never waits (decision 0821); `location_last` and `location_answers` (migration `20261128T171500_location_on_demand.sql`), the expiry on read and by `Runner.SweepLocations` (decision 0822); the fallbacks in order, `weather.home` read when the registry has it (decision 0823); the memory pass reading the reply with the positions taken out (decision 0825); `location.keep_for`, `location.composer_control`, `location.sweep_every`; `turn.PersonPosition` for the weather connector. Decision 0826 says which parts of 0600 to 0603 still hold.
- **Changed from the plan**: decisions 0820 to 0826 (seven, not "0820 onwards"); a composer tap also becomes the last known position; a recorded turn for the test tenant, `turns/location.json`. `weather.home` is not defined here: P7-11 owns it.
- **The proof**: every line of the spec's proof, in `internal/turn/getlocation_test.go` (ten tests) and `internal/tools/approval/location_test.go`; `web/app/test/locationAsk.test.ts` (7 tests); lines added to the standing check `location` (`tools/verify/locationdemand.go`), seen to fail when `get_location` stopped asking; a browser check at 1280 and 375 pixels, light and dark, with a stand-in position (`docs/architecture/location.md`, "Checked by"; the journal).
- See `docs/journal/2026-11-28-chats-015.md` and `docs/architecture/location.md`.
