# 0900. Weather's sources are an ordered list, in a package of their own, run as a built-in admin connector

November 29, 2026 · decided in P7-11

## The question

The spec makes weather "a built-in connector named `weather`, transport `builtin`, written in Keystone (as Gmail and Calendar are)", one of the admin's general connectors, with Open-Meteo and the Weather Service now and four keyed providers in P7-12, "tried in order after the default, or before it when the person puts their own first". Where does the code go, and what shape lets P7-12 add its providers without reworking it?

## The decision

- **`internal/weather`** holds the sources, the answer shape, the words, the cache and the arguments. It reaches no person's record and reads no setting: the connector hands it the person's units, coordinates already rounded, the ledger and the install's options. It imports `net/http` and is on `offline`'s list.
- **A source is a value** (`weather.Source`): its id, label, attribution line, ledger service, limits, reserve, key fingerprint, the kinds it answers, and a `Fetch` function. Every source answers in one shape (`weather.Answer`), so the words and the attribution are written once.
- **The list is in order:** `Service.Defaults()` (Open-Meteo, the Weather Service), with `Call.Keyed` after them, or before them with `Call.KeyedFirst`. P7-12 builds a `Source` for each keyed provider from the person's vault or the install vault and passes them in; nothing in `Ask` changes.
- **The connector** is `internal/connectors/weather.go`: the transport `builtin` in `sharedconnectors`, a branch in `offerShared` that makes Keystone's own tools as `googleTool` does, and `callBuiltin`, which reads the connector again and counts the call on `connector:weather` as any admin connector's call is counted.

## Why

- **One path for every admin connector.** As a general connector, weather gets `connectors.general_off`, the per-chat switch, the person's policies, the admin's limits, counts and screens, and the tool loop's audit, with no code of its own for any of them.
- **A package that reads nothing** can be checked alone against a stand-in, and the admin's view or another lane can use it without reaching a person's content.
- **Sources as values** keep P7-12 to writing four `Fetch` functions and where their keys come from.

## What it costs

- Two counts for one call: the connector's (`connector:weather`, for the admin's screens) and each source's (`weather.openmeteo`, `weather.nws`). The admin's connector row shows the first; Open-Meteo's standing is in the ledger but has no screen of its own yet.
