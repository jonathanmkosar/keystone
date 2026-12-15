# Shared services

Folder: `internal/sharedservice`

One server address serves every person on an install, so a free service's limits are the install's, not each person's. This package keeps a service the whole install shares in bounds: an admin connector now (P7-10, [connectors.md](connectors.md), "The admin's connectors"), and the weather sources next (P7-11). It generalizes the five states and the soft tests of the search providers (P7-06, [web-search.md](web-search.md)) from search to any shared service, in code of its own: `internal/tools/web` is unchanged and keeps its own.

It reads no setting and reaches no network: its caller gives the limits and the rules, makes the call, and says how it went. Decisions [0780](decisions/0780-shared-service-states-are-a-package-of-their-own.md) and [0781](decisions/0781-the-reserve-is-held-back-from-everyone-and-a-call-is-counted-as-it-is-let-through.md).

## Limits and the reserve

A service has limits a minute, an hour, a day and a month (`Limits`), counted for the whole install in UTC windows: a minute and an hour from their start, a day from midnight, a month from the first. Zero is no limit of that length.

`Rules.ReservePercent` of each limit is held back from everyone: a window is spent when what was counted reaches the limit less the reserve (`Rules.Cap`, never below one call). So no one person can spend the last of a window's calls, and the service's own count, which may run a little ahead of Keystone's, is not reached. A call is counted as it is let through, in every window and for its person, so calls made at the same moment cannot pass a limit together; a call that then fails was still counted, as the service most likely counted it too.

## States

| State | Entered when | Leaves when |
| --- | --- | --- |
| `ready` | At first, or after a call or a check is answered. | One of the below. |
| `cooling` | A rate limit with a wait under `Rules.CoolingMax`: the wait given, or `Rules.CoolingFor`. | The wait has passed. |
| `out` | A window is spent (until the window ends), the service says its own limit is spent (until the reset it gave, or a soft test `Rules.TestFirst` later), or a rate limit's wait is `Rules.CoolingMax` or more (until the wait ends). | Its known return passes, or a soft test is answered. |
| `failing` | `Rules.FailAfter` failures of its own in a row: unreachable, timed out, an answer it should not give. | A soft test is answered, the first `Rules.FailCooldown` after. |
| `refused` | Its token is refused. | The token changes: a fingerprint of the refused token is kept with the state, never the token. Never tested. |

A call to a service that takes none is refused with a `*Closed`, whose words say why and when it is expected back ("it is out (the install's 100 calls a day are spent, less the 20% held in reserve), and is expected back at 00:00 UTC on 29 November 2026"); a refused token says it takes no calls until the token is changed.

## Soft tests

An `out` service with no known return, or a `failing` one, lets one call through alone when its test is due, never two at a time in the server: the ledger holds which services have a test in flight. An answered test brings it back; a failed one doubles the wait, up to `Rules.TestMax`. A call stopped before the service could answer (`Neutral`) says nothing and lets the next call be the test. A service with a check that costs no call (listing a connector's tools) is tested with `Probe`, which runs only when a test is due unless forced, as the admin's "check now" is.

## The ledger

`Open(folder)` is the ledger of `data/admin/` (one for each folder in the server, sharing its lock and its tests in flight). Its database, `data/admin/services.db`, is opened for each piece of work, as `data/admin/search.db` is, and made when the first call is counted:

| Table | What it holds |
| --- | --- |
| `service_states` | Each service's `State`, as JSON. |
| `service_counts` | Calls in each window (`span`: minute, hour, day, month; `start`). Minute and hour counts older than two days are let go. |
| `service_use` | Each person's calls of each service, by month. |

| Call | What it does |
| --- | --- |
| `Admit(ctx, Call)` | Lets a call through (a `*Ticket`, with `Test` set for a soft test) or refuses it with a `*Closed`. `Call` names the service (`connector:<name>`, or P7-11's `weather.openmeteo`), the person, the token's fingerprint, the limits, the rules and the time. |
| `Ticket.Done(ctx, Outcome, now)` | How the call went: `Answered`, `Neutral`, `RateLimited` (with the wait), `Spent` (with the reset), `Unavailable`, `Refused`. |
| `Probe(ctx, Call, force, check)` | A check that costs no call, as a soft test. |
| `Stand(ctx, Call)` | Where a service stands now: state, when it is back, the calls in each window, the limits and the caps less the reserve, and each person's calls this month. It writes nothing. |
| `Forget(ctx, service)` | Removes a service's state and counts, when what it was is removed. |

## For P7-11

Weather counts Open-Meteo for the whole install with `Admit` on the service `weather.openmeteo`, its limits from `weather.openmeteo_per_minute`, `_per_hour` and `_per_day` and the reserve from `weather.reserve_percent`; a source that is out answers `*Closed`, and the tool passes over it to the next, or says when weather is back from `Closed.Back`. A cache in front of `Admit` makes two people asking about one place one call.

Built so in P7-11 ([weather.md](weather.md)): each source a weather call reaches is admitted with its own service, limits and reserve (`weather.openmeteo`; `weather.nws` with no limit), on the `connectors.*` rules, and `Done` is told how it went; the connector's own call is counted on `connector:weather` as well.

## Checked by

- `go test ./internal/sharedservice`: the reserve holding a day at eight calls of ten for two people, the ninth refused until midnight and not a second before, with each person's use; each window counted, and back at the next minute; a cap never below one; a rate limit cooling for the wait given, for `CoolingFor` with none, and a wait past `CoolingMax` out; two failures and a success start the count again, three make it failing; the test at the cooldown let through alone and a second refused; the waits 30m, 1h, 2h, 2h (the cap); an answered test back; a stopped test letting the next call through; a refused token refused a month later, never probed, and back with a new one; a probe only when due, counting no call, and forced; nothing written until a call is counted, one ledger for a folder, and forgetting; the rules and limits checked.
- Through the admin's connectors, in `go test ./internal/connectors` (connectors.md).
