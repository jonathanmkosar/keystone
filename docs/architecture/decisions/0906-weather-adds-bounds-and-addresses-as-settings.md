# 0906. Weather adds its bounds, sizes, wait and addresses as settings beyond the spec's table

November 29, 2026 · decided in P7-11

## The question

The spec's table lists eleven settings. Building the tools needed more values someone might change: how many days a forecast gives when none are asked for, how many hours hour by hour, how many past days at once, how much of an alert is kept, how many answers are cached, how large an answer may be, how long a source may take, and where each source is. Are they constants, or settings?

## The decision

Settings, all install scope and read at start (`restart`), in `settings/agents.json`:

| Key | Default |
| --- | --- |
| `weather.default_days` | 7 |
| `weather.hourly_max` | 48 |
| `weather.history_max_days` | 31 |
| `weather.alert_chars` | 600 |
| `weather.cache_max` | 2000 |
| `weather.max_bytes` | 2000000 |
| `weather.timeout` | 15s |
| `weather.openmeteo_forecast_endpoint`, `_history_endpoint`, `_air_endpoint`, `_geocoding_endpoint` | Open-Meteo's public addresses |
| `weather.nws_endpoint` | `https://api.weather.gov` |

Each address must be https with no query, as the Google endpoints must. The stand-in of tests and verify is reached through `WeatherOptions.OnThisMachine`, which is not a setting: the server Keystone ships reaches the sources at public addresses only, checked as they connect.

`weather.max_days` is held from 1 to 16, Open-Meteo's most; `weather.home` and `weather.units` are the person's, as the spec says, and `weather.home` is also `get_location`'s home place.

Two values stay constants with their reasons in the code: geocoding is asked for three places of a name (the first is used, the others named), and the boxes around the United States, which are geography.

## Why

`AGENTS.md`: "A value someone might change is a setting in `settings/<lane>.json`, not a constant in code."

## What it costs

Twenty-two weather settings, twenty of them on the admin's install page. They read as one group by their keys and titles.
