# 0823. The home place is weather.home, read when the registry has it

November 28, 2026 · decided in P10-08

## The question

After the last known position the spec falls back to the person's `weather.home`. That setting belongs to the weather connector (P7-11), which is not built. Does P10-08 add it, and what does `get_location` make of a home place that may be a name rather than coordinates?

## The decision

- **P10-08 does not add `weather.home`.** It reads the key (`turn.KeyWeatherHome`) only when the settings registry has it, so the setting stays P7-11's, in its own lane file, and the two never both define it.
- **"latitude, longitude"** (two numbers in range, a comma between) gives coordinates, rounded to `location.decimals`, with the source `home`.
- **Anything else** is given to the model as the place's name, at most 300 characters, also with the source `home`. No geocoding: `get_location` calls no outside service.
- Until P7-11 adds the setting there is no home place, and the fallback after the last known position is "no position known". The tests put the setting in a registry of their own to prove the order.

## Why

- A setting defined in two lanes' files fails the registry at merge. Reading by key is the smallest join between the two items.
- The weather connector geocodes a place name with Open-Meteo under its own rules; `get_location` gives the model what the person typed and lets the model, or the weather tool, use it.

## What it costs

- The standing check proves the home place only through the tests until P7-11 lands; the check's server half sees "no position known" where the home place would be.
