# Spec: default connectors, and weather

Written from `docs/briefs/default-connectors-and-weather.md` (clear, one answer assumed). The items are P7-10 to P7-12 in `docs/plan/items/`. When this spec and the code disagree, this spec wins until a decision record changes it. The four fixed rules hold, and every value someone might change is a setting.

## Part 1. Default connectors

### Three groups

The same pattern as search providers (`SPEC-web-search.md`):

- **General connectors**: the admin's, for everyone.
- **Connectors for one person**: the admin's, for that person only.
- **Own connectors**: each person's, as today. A person manages only what they added.

The admin's connectors are kept in `data/admin/`, each with `for`: `everyone` or one person's id, and their tokens in the install vault. No route returns a token. The `tenant-admin` setting `connectors.general_off` lists the general connectors one person does not get.

### What the admin may add

- A remote connector, under the address rules a person's has (decision 0311).
- A built-in connector: weather now, and others later.
- A command connector, from the command line only: `go run ./tools/admin connector add` (decision 0310 stands).

### For a person

- A chat is offered the person's own connectors, then the admin's for them, then the general ones not switched off for them. Each is still switched on or off per chat, as today.
- A person sees the admin's connectors by name and state. They cannot change them, but they set the policy (always, ask, never) for each of their tools, as for their own.
- An admin connector's name is reserved: a person's own connector cannot take it.
- Each call runs for the person who made it. It is in their audit log, and the admin's count gains one. A session with an admin connector is kept for each person (`connectors.Pool` keyed by person and connector).

### Limits on a shared connector

An admin connector may carry limits: calls a minute, an hour, a day and a month, counted for the whole install. It uses the states and soft tests of P7-06 (`ready`, `cooling`, `out`, `failing`, `refused`), generalized from search providers to any shared service. A call to one that is out is answered with when it is expected back. A setting holds a reserve back, so one person cannot spend the last of a day's calls.

### Screens

Watching in Operations, changing in settings, as for search:

- **A person's Settings → Connectors:** their own connectors, and below them the admin's they get, by name and state.
- **A person's Operations:** the state and use of each connector they have.
- **The admin's settings → Providers → Connectors → General**, and **A person → Connectors:** add, token written and never shown, limits, enable, and the general connectors switched off for that person.
- **The admin's Operations:** each admin connector's state, calls today and this month against its limits, and use for each person.

## Part 2. Weather

### The connector

A built-in connector named `weather`, transport `builtin`, written in Keystone (as Gmail and Calendar are: decision 0350). A new install has it as a general connector, switched on. The admin can switch it off for everyone or for one person, and a person can switch it off in a chat.

### Tools

All read only.

| Tool | Input | Gives |
| --- | --- | --- |
| `weather_forecast` | a place or coordinates; `days` (up to `weather.max_days`); `hourly` yes or no | Daily (and hourly) temperature, rain chance and amount, wind, conditions. |
| `weather_current` | a place or coordinates | Conditions now. |
| `weather_history` | a place or coordinates; a start and end date | Daily values for past dates. |
| `weather_air_quality` | a place or coordinates | Air quality index and its parts. |
| `weather_alerts` | a place or coordinates in the US | Active watches and warnings. Outside the US it says there is no source. |

**Place or coordinates.** A place name is turned into coordinates by Open-Meteo's geocoding. With neither, the tool uses the person's position from `get_location` (P10-08, under its approval for the account), then their `weather.home`. Coordinates are rounded to the person's `location.decimals` before they leave Keystone.

**Results** are numbers and short labels in the person's `weather.units`, with one line of attribution naming the source that answered (for Open-Meteo: "Weather data by Open-Meteo.com, CC BY 4.0"). Alert texts are the service's own words, so weather results are outside content, as every connector's are by default.

### Sources

- **Open-Meteo** (default, no key): forecast, current, history, air quality and geocoding. Free for non-commercial use, with attribution.
- **National Weather Service** (no key, US only): alerts. It asks every caller to identify itself in the User-Agent header: `weather.user_agent`. The shipped value names the software only; the owner may add a contact of his own in his settings, never in the repo.
- **With a key** (P7-12), added by a person as their own, or by the admin: OpenWeatherMap, Visual Crossing, WeatherAPI.com and Tomorrow.io, for forecast and current conditions. They are tried in order after the default, or before it when the person puts their own first. Each kind's request and limits are checked against its documentation when it is built, and recorded in a decision record.

### Limits and cache

- Open-Meteo's limits are counted for the whole install, because every person's calls come from one address: `weather.openmeteo_per_minute`, `_per_hour` and `_per_day`, stopping at `weather.reserve_percent` short of each.
- Answers are cached for the whole install by source, rounded coordinates, tool and input: `weather.cache_for` for forecasts and current conditions, `weather.history_cache_for` for history. Two people asking about the same place share one call.
- A source that is out is passed over to the next. With none left, the tool says when weather is expected back.

### In a held chat (assumed)

Weather works in a chat held for sensitive content, with coordinates only: the person's position from `get_location`, or their home place. A place typed into the tool is refused there, because it is words the model chose. Nothing from the chat is sent. Decision 0252 still keeps web search and fetch off. The owner may change this answer.

### Settings

| Key | Type | Default | Scope |
| --- | --- | --- | --- |
| `connectors.general_off` | string | empty | tenant-admin |
| `weather.home` | string | empty | tenant |
| `weather.units` | string | `metric` | tenant |
| `weather.max_days` | int | 16 | install |
| `weather.user_agent` | string | the software's name and version | install |
| `weather.openmeteo_per_minute` | int | 600 | install |
| `weather.openmeteo_per_hour` | int | 5000 | install |
| `weather.openmeteo_per_day` | int | 10000 | install |
| `weather.reserve_percent` | int | 20 | install |
| `weather.cache_for` | duration | 20m | install |
| `weather.history_cache_for` | duration | 24h | install |

The admin's defaults for each person's own settings (P15-03) can set `weather.home` and `weather.units` for new people.

## Proof

- A person is offered their own connectors, then the admin's for them, then the general ones not switched off for them. A connector for one person is never offered to another. A person cannot change an admin connector or see its token.
- An admin connector's calls are in each caller's audit log and in the admin's counts. Its limits move it through the states, with soft tests, and the reserve holds.
- On stand-ins on this machine only: each weather tool's answer from Open-Meteo, with attribution; a place geocoded; the position from `get_location`, then `weather.home`, used when no place is given; coordinates rounded before sending; US alerts from the Weather Service with its User-Agent, and a plain answer outside the US.
- Two people asking for the same place within `weather.cache_for` make one call. Open-Meteo's counts stop at the reserve, the next source answers, and with none left the tool says when weather is back.
- In a held chat, weather answers for the position from `get_location` and the home place, and refuses a typed place.
- A new install has `weather` for everyone; the admin can switch it off for one person.
- P7-12: each keyed provider's request on a stand-in, and the live check with the owner's keys.
