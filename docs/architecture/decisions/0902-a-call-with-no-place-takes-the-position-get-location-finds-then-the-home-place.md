# 0902. A call with no place takes the position get_location finds, then the home place, rounded before it leaves

November 29, 2026 · decided in P7-11

## The question

"With neither [a place nor coordinates], the tool uses the person's position from `get_location` (P10-08, under its approval for the account), then their `weather.home`. Coordinates are rounded to the person's `location.decimals` before they leave Keystone." How does the connector reach the position without importing the turn, and what does it do when the position is not allowed?

## The decision

- **A hook.** `connectors.WeatherOptions.Locate` is handed `turn.PersonPosition` by `internal/app`, which keeps to `get_location`'s policy: with `always`, the page that follows the turn is asked, then the last known position, then the home place; with anything else only the home place, since nobody was asked. The weather tool never asks a card of its own.
- **The home place** is coordinates written as "latitude, longitude", or a name, which is looked up with geocoding like a place given.
- **Nothing known:** the answer tells the model to ask the person where, or to call `get_location`, which asks them, and pass its coordinates.
- **Rounding** is done once, in the connector, for every way a place is found: `weather.Round` to `location.decimals` (1 to 4), and every address is written from the rounded point with exactly its decimals. A geocoded place's own coordinates are rounded before any weather source is sent them; the geocoding service is sent the name only.
- `internal/turn` is not changed: `PersonPosition` and `weather.home` were made ready for this by P10-08.

## Why

- `internal/connectors` cannot import `internal/turn` (the turn imports it), and the hook keeps the policy in one place.
- Asking the page only under `always` keeps P10-08's promise: a person who has not allowed it for their account is asked by `get_location`'s own card, which the model can call.

## What it costs

- A person who answers `get_location`'s card once, without allowing it for the account, then asks the weather with no place gets their home place, not that position; the model can pass `get_location`'s coordinates, except in a held chat (decision 0903).
