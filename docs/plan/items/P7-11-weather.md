# P7-11. The weather connector

Status: doing (agents)
Lane: agents
Depends on: P7-10
Owner gate: None.
Built without the gate: Everything.
Scope: The built-in `weather` connector on a new `builtin` transport, its five tools, geocoding, the shared position and `weather.home`, rounding to `location.decimals`, Open-Meteo and the National Weather Service, attribution, install-wide counts and cache, held-chat behaviour (assumed), the `weather.` settings, and `weather` as a general connector on a new install.
Proof: Every Part 2 line of the spec's proof except P7-12's.

See `docs/plan/SPEC-connectors-and-weather.md`, Part 2, for the design this item delivers; `docs/plan/PLAN.md` for the intent; and `docs/plan/PARALLEL.md` for lanes and gates.

## Plan

Branch `agents/p7-11-weather`, cut from `reboot` at f4276f4.

- **`internal/weather`** (new): the sources and the tools' words, reaching no person's record. A source list in order (Open-Meteo for forecast, current, history, air quality and geocoding; the National Weather Service for US alerts), shaped so P7-12 adds keyed sources for a person or the admin, before or after the default. One answer shape for every source, written as numbers and short labels in the person's units with one line of attribution. An install-wide cache by source, rounded coordinates, tool, input and units (`weather.cache_for`, `weather.history_cache_for`); each call that misses goes through the shared service ledger (`weather.openmeteo` with `weather.openmeteo_per_*` and `weather.reserve_percent`; `weather.nws` with no limit), and a source that is out is passed over; with none left the tool says when weather is back.
- **`internal/sharedconnectors`**: the transport `builtin`; a built-in connector is switched off, never removed.
- **`internal/connectors`** (`weather.go`, new, and small branches in `shared.go` and `offer.go`): the built-in connector's tools are Keystone's own, offered with their line; a call re-reads the connector, is counted on `connector:weather` for the admin, reads the person's `weather.units` and `location.decimals`, refuses a typed place or typed coordinates in a held chat, and with no place takes the position from a hook (`get_location`'s `turn.PersonPosition`, then `weather.home`); results are outside content. `EnsureBuiltins` makes `weather` for everyone when the install has none.
- **`internal/app`** (`weather.go`, new): the hook from `turn.PersonPosition`, and the seeding the server calls at start (one line in `cmd/keystone/serve.go`).
- **Settings** in `settings/agents.json`: the spec's `weather.*` rows, and the endpoints, timeout, hourly and history bounds, alert length and cache size.
- **Screens**: the admin's Connectors row says "built into Keystone" for a built-in connector, with no token and no Remove; provisional on P1-07.
- **Proof**, on stand-ins on this machine only: each tool's answer with attribution; a place geocoded; the position, then `weather.home`; coordinates rounded before sending; US alerts with the User-Agent and a plain answer outside the US; two people one call; the reserve, the next source, and when weather is back; the held chat; `weather` for everyone and switched off for one person.
</content>
</invoke>
