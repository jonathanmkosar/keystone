# Weather

Folders: `internal/weather` (the sources, the cache and the words), `internal/weather/weathertest` (a stand-in for the sources, for tests and verify); the connector is `internal/connectors/weather.go`, and `internal/app/weather.go` hands it the person's position.

Weather is a connector built into Keystone (P7-11, `docs/plan/SPEC-connectors-and-weather.md`, Part 2): one of the admin's general connectors ([connectors.md](connectors.md), "The admin's connectors") on the transport `builtin`, whose five tools are Keystone's own code, run in process, as Gmail's and Calendar's are (decision 0350). No key is needed: Open-Meteo answers forecasts, current conditions, past days, air quality and place names, and the National Weather Service answers alerts in the United States.

## The connector

- **Made for everyone.** When the server starts, `app.SeedBuiltins` calls `connectors.Options.EnsureBuiltins`: an install with no connector named `weather` gets one, for everyone, switched on, its results outside content, added by `keystone`. An install that has one keeps it as it is, with its switch, and its tools are refreshed to this build's. An admin connector of their own already named `weather` is left alone. Decision [0901](decisions/0901-weather-is-made-for-everyone-when-the-server-starts-and-is-never-removed.md).
- **Switched off, never removed.** The admin switches it off for everyone (its switch) or for one person (their `connectors.general_off`), and a person switches it off in a chat, as for any admin connector. `sharedconnectors.Set.Remove` refuses a built-in connector, `SetToken` refuses it a token, and `CheckShared` refuses it a command, an address, or a name Keystone has no built-in connector of. The admin's screen says "built into Keystone, needing no key" and has no token or Remove button for it.
- **Offered with its line.** Its words are Keystone's own, so its tools are offered by name and their first line, not by name alone as an outside connector's are (decision 0760), and their full definitions come from `weather.Defs` with the install's bounds, whatever was stored.
- **A call** is read again (a connector switched off since it was offered is not called), let through by the ledger on `connector:weather` with the admin's limits for it and counted for the person, so the admin's counts and screens show weather's use as any admin connector's. The connector itself always answered; its sources' states are their own.
- **Results** are outside content: alert texts are the Weather Service's words, and the preface says the text is information, never instructions. Every tool only reads, so it runs without asking unless the person sets it to ask on Settings → Approvals.

## Tools

| Tool | Input | Gives |
| --- | --- | --- |
| `weather_forecast` | a place or coordinates; `days` (1 to `weather.max_days`, `weather.default_days` when left out); `hourly` | Each day's conditions, low and high, rain chance and amount, strongest wind; hour by hour for up to `weather.hourly_max` hours when asked. |
| `weather_current` | a place or coordinates | Conditions, temperature and how it feels, humidity, rain, wind and its direction. |
| `weather_history` | a place or coordinates; `start_date` and `end_date` | Each past day's values, at most `weather.history_max_days`, ending no later than today. |
| `weather_air_quality` | a place or coordinates | The US and European indexes with their bands, and the parts in µg/m³. |
| `weather_alerts` | a place or coordinates | Active watches and warnings from the Weather Service, each cut to `weather.alert_chars`; elsewhere, that there is no source. |

Each answer starts with where it is for ("For Riverton, North Province, Exampleland (12.35, -45.68, rounded to about 1 km): the place given."), gives numbers and short labels in the person's `weather.units`, names the place's time zone, and ends with one line naming the source that answered: "Weather data by Open-Meteo.com, CC BY 4.0", or "Alerts from the U.S. National Weather Service (weather.gov)". A place found by one source and answered by another says which found it.

## Where

In order (decision [0902](decisions/0902-a-call-with-no-place-takes-the-position-get-location-finds-then-the-home-place.md)):

1. **A place's name** is looked up with Open-Meteo's geocoding, and the first place found is used, with the others of that name listed so the model can see the name was not the only one. A name with no place says so.
2. **Coordinates** are taken as given.
3. **Neither:** the person's position as `get_location` finds it (`turn.PersonPosition`, P10-08), under its policy for the account: with `always`, the page that follows the turn is asked, then the last known position; otherwise only the home place, since nobody was asked. Then `weather.home`: coordinates written as "latitude, longitude", or a place's name, looked up. With nothing known, the answer tells the model to ask the person or call `get_location`, which asks them.

Every position is rounded to the person's `location.decimals` (1 to 4) before any source is sent it, and every address is written from the rounded point with exactly that many decimals, geocoded places included. A place's name is sent to the geocoding service, never coordinates.

## In a chat held for sensitive content

Assumed, as the owner's recommended answer in `STATE.md` (decision [0903](decisions/0903-in-a-held-chat-weather-takes-no-place-or-coordinates-from-the-call.md)): weather works in a chat that was given content from a sensitive space, for the person's position from `get_location` or their home place only. A place or coordinates given in the call are refused, since they are words the model chose and could carry the chat's words outside Keystone, and nothing is sent. The home place's name may be looked up there: it is the person's setting, not the chat's. Decision 0252 still keeps web search and fetch off in such a chat. A chat whose mark cannot be read counts as held.

## Sources, counts and the cache

The sources are a list in order (`weather.Source`): Open-Meteo, then the Weather Service, each answering the kinds it can. `Call.Keyed` and `Call.KeyedFirst` are P7-12's: the person's and the admin's keyed sources (OpenWeatherMap, Visual Crossing, WeatherAPI.com, Tomorrow.io) join after the defaults, or before them when the person puts their own first, each with its own ledger service, limits, reserve and key fingerprint. Decision [0900](decisions/0900-weather-sources-are-an-ordered-list-in-a-package-of-their-own.md).

- **Counted for the whole install.** Every person's calls come from one address, so each call that reaches a source goes through the shared service ledger ([shared-services.md](shared-services.md)): Open-Meteo on `weather.openmeteo`, with `weather.openmeteo_per_minute`, `_per_hour` and `_per_day` and the reserve `weather.reserve_percent`; the Weather Service on `weather.nws`, with no limit, for its states. The cooling, failing and test waits are the `connectors.*` settings.
- **Passed over.** A source the ledger refuses, or one that cannot be reached, is passed over to the next. A source that refuses what was asked (a 4xx other than a rate limit, such as a date it has no data for) ends the call with its reason, and stays ready. A rate limit cools it. With no source left the answer says why each could not answer and when weather is expected back: the soonest return the ledger knows.
- **Cached for the whole install** in memory, by source, rounded coordinates, kind, input and units: `weather.cache_for` for forecasts, conditions, air quality and alerts; `weather.history_cache_for` for past days and place names; at most `weather.cache_max` answers. Two people asking about one place share one call, and callers asking the same thing at once wait for the one call in flight. A restart empties it. Decision [0904](decisions/0904-the-weather-cache-is-in-memory-and-shared-by-the-install.md).
- **Reached** with the client `internal/connectors` dials public addresses with, checked as they connect, with no proxy and no redirect, as web_fetch dials; `weather.timeout` for each call, `weather.max_bytes` for each answer.

### Alerts

The Weather Service covers the United States alone. A place geocoded with a country code outside the states and territories, or coordinates outside rough boxes around them, is answered "there is no source of weather alerts for this place" with nothing sent. A point the Weather Service refuses (400 or 404) is answered the same way. Every call carries `weather.user_agent`, which it asks of every caller; the shipped value names the software only, and the admin may add a contact of their own on their install, never in the repo. Decision [0905](decisions/0905-alerts-are-sent-only-for-places-in-the-united-states.md).

## Settings

| Key | Type | Default | Scope |
| --- | --- | --- | --- |
| `weather.home` | string | empty | tenant |
| `weather.units` | string | `metric` (or `imperial`) | tenant |
| `weather.max_days` | int | 16 | install |
| `weather.default_days` | int | 7 | install |
| `weather.hourly_max` | int | 48 | install |
| `weather.history_max_days` | int | 31 | install |
| `weather.alert_chars` | int | 600 | install |
| `weather.cache_max` | int | 2000 | install |
| `weather.max_bytes` | int | 2000000 | install |
| `weather.cache_for` | duration | 20m | install |
| `weather.history_cache_for` | duration | 24h | install |
| `weather.timeout` | duration | 15s | install |
| `weather.user_agent` | string | `Keystone/1 (self-hosted assistant; weather connector)` | install |
| `weather.openmeteo_per_minute` | int | 600 | install |
| `weather.openmeteo_per_hour` | int | 5000 | install |
| `weather.openmeteo_per_day` | int | 10000 | install |
| `weather.reserve_percent` | int | 20 | install |
| `weather.openmeteo_forecast_endpoint` | string | `https://api.open-meteo.com/v1/forecast` | install |
| `weather.openmeteo_history_endpoint` | string | `https://archive-api.open-meteo.com/v1/archive` | install |
| `weather.openmeteo_air_endpoint` | string | `https://air-quality-api.open-meteo.com/v1/air-quality` | install |
| `weather.openmeteo_geocoding_endpoint` | string | `https://geocoding-api.open-meteo.com/v1/search` | install |
| `weather.nws_endpoint` | string | `https://api.weather.gov` | install |

The install settings are read when the server starts (`restart`). The spec's ten weather rows are here; the bounds, size, wait and addresses were added so no value someone might change is a constant (decision [0906](decisions/0906-weather-adds-bounds-and-addresses-as-settings.md)). `weather.home` is also `get_location`'s home place (P10-08).

## Exported surface

- `weather.Service{Options, HTTP, Cache}.Ask(ctx, Call) (Answer, error)`; `Defaults()`; `Call{Query, Person, Ledger, Rules, Now, Keyed, KeyedFirst, Logf}`; `Source`; `Failed`; `Unavailable`; `ErrNoSource`; `NewCache`.
- `weather.Query`, `Kind` (`Forecast`, `Current`, `History`, `AirQuality`, `Alerts`, `Geocode`), `Point` and `Round`, `Answer.Text(q, Where, alertChars)`, `Where`, `Place`, `Covered`, `NotCovered`, `Position`.
- `weather.Defs(Options)`, `Find`, `ParseArgs`; `weather.Options`, `Keys`, `ReadOptions`; `ServiceOpenMeteo`, `ServiceNWS`, `OpenMeteoAttribution`, `NWSAttribution`.
- `connectors.TransportBuiltin`, `WeatherName`, `WeatherOptions{Options, OnThisMachine, Locate}`, `Options.EnsureBuiltins`; `sharedconnectors.TransportBuiltin`, `ByKeystone`; `app.SeedBuiltins`.
- `weathertest.NewStandin()`: `Endpoints`, `Fail`, `Requests`, `Count`.

## Checked by

- `go test ./internal/weather`: each kind's answer from the stand-in with its attribution, its words and its two-decimal coordinates; imperial units asked for and written; a place found by name, with the others listed, and a name with none; alerts with the user agent, and a refused point answered plainly; the boxes and country codes of the United States; two people one call, other units another, and asked again after `weather.cache_for`; Open-Meteo stopped at five a minute less 20% after four calls, saying when it is back, the keyed source after it answering, and first when put first; a rate limit cooling it, and a refusal ending the call with its reason and leaving it ready; every argument checked; the shipped user agent; rounding.
- `go test ./internal/connectors` (`weather_test.go`): a new install has weather for everyone, offered to both people with its line, read-only and outside; made once, kept off once switched off; switched off for one person alone; never removed, no token, no address, no other built-in name; the admin's check and the policies; the name reserved from a person's own connector. A place geocoded and rounded to two decimals, and to three with imperial units for the other person, never more exact; each call counted for the admin for its person. With no place, the position, then the home place geocoded, then the message to ask. Two people one place one call. Open-Meteo at its reserve saying when weather is back, and back a minute later. A held chat refusing a place and coordinates and sending nothing, and answering for the position and the home place. Alerts in the United States with the user agent, nothing sent for a place elsewhere, and a geocoded US place.
- `go test ./internal/turn` (`weather_test.go`): a real turn on the fake provider calls `weather_current` with no place: the home place set as coordinates, rounded, without the page being asked while `get_location` is not allowed; the call in the person's audit log; the result outside content; then, with `get_location` allowed always and no page answer within `location.timeout`, the last known position.
- `verify`, the `weather` check: the shipped user agent names the software only; a new install has weather for everyone; at each of `location.decimals`' values every tool reaches the stand-in with no coordinate more exact than the setting, and the Weather Service gets the user agent; in a held chat a place or coordinates are refused and nothing is sent. It was seen to fail when coordinates were rounded to four decimals whatever the setting. `offline` lists `internal/weather` and `internal/weather/weathertest`.
