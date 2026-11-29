# 0780. Shared service states are a package of their own

November 28, 2026 · decided in P7-10

## The question

The spec gives an admin connector's limits "the states and soft tests of P7-06 (`ready`, `cooling`, `out`, `failing`, `refused`), generalized from search providers to any shared service" (`SPEC-connectors-and-weather.md`, Part 1). P7-06's states live in `internal/tools/web/state.go`, tied to a search provider's entry (its monthly quota, its reset day, what the provider reported is left). Where does the general version live?

## The decision

A new package, `internal/sharedservice`, with the five states, the soft tests one at a time with a doubling wait, limits a minute, an hour, a day and a month counted for the whole install, a reserve, and a ledger in `data/admin/services.db`. It is written new, from P7-06's rules, and `internal/tools/web` is not changed: search keeps its own states.

## Why

- **The admin side may use it.** `adminview` and `adminapi` may not reach `internal/tools/` (the `admin isolation` check, decision 0655), so the admin's Operations rows could not read states kept there.
- **Another lane is editing `internal/tools/web`** (P7-09) at the same time; moving its states would have been a change under its feet.
- **Windows a service counts itself.** A search provider's quota is the provider's, monthly, and partly reported by it; a shared connector's or Open-Meteo's limits are Keystone's own counts over short windows, so "out" mostly has a known return (the window's end) and needs no test.
- **P7-11 builds on it** for Open-Meteo's install-wide counts, with no connector in between.

## What it costs

- Two versions of the same five states. Folding search onto `sharedservice` later is possible: its states would need the monthly quota, the reported remainder and the reset day as one more kind of limit.