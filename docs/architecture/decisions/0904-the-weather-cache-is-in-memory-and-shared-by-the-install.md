# 0904. The weather cache is in memory and shared by the install, and a call in flight is shared too

November 29, 2026 · decided in P7-11

## The question

"Answers are cached for the whole install by source, rounded coordinates, tool and input: `weather.cache_for` for forecasts and current conditions, `weather.history_cache_for` for history. Two people asking about the same place share one call." Where is the cache kept, and what of air quality, alerts and place names?

## The decision

- **In memory**, one `weather.Cache` for each set of options the server reads, shared by every person's pool: a map by source, kind, rounded coordinates (written with their decimals), units and input (days, hourly and hours; the dates; a place's name folded to lower case). At most `weather.cache_max` answers; a full cache lets go of those past their time, then the one nearest its end.
- **`weather.cache_for`** keeps forecasts, current conditions, air quality and alerts; **`weather.history_cache_for`** keeps past days and place names, which change slowly.
- **A call in flight is shared:** a second caller asking the same thing while the first call is out waits for it, so two people at the same moment also make one call.
- Units are part of the key, so a metric answer is never given to a person who reads imperial.
- An answer is checked in the cache for each source in order before any source is called.

## Why

- Nothing in a weather answer belongs to a person, so one cache for the install is right, and memory is enough: a restart costs one call per place.
- A database would keep answers across restarts and add a file to `data/admin/` for little gain.

## What it costs

- Alerts may be up to `weather.cache_for` old (20 minutes by default). The admin can shorten it; 0s keeps none.
- Two people with different `location.decimals` asking about one place make two calls, since their points differ.
