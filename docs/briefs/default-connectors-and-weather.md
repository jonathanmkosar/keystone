# Brief: default connectors, and weather

Type: new
Requester: the owner
Owner: the owner
Status: clear (one answer assumed)
Last updated: November 28, 2026

## The ask

"What are some basic weather mcp or connectors we could add? This would be general default mcp that each users gets so what are limits and quota to do that give me options that a user could add as well. Do we have that ability now?" Then: "Yes let's do that."

## The problem

Every connector today is one person's own. The admin cannot give everyone a connector, so a basic tool such as weather has to be set up by each person, and nothing watches a shared service's limits.

## Done looks like

- The admin gives connectors to everyone or to one person, and can switch a general one off for one person. A person still adds their own.
- Every person has weather from the start: forecasts, current conditions, history and air quality worldwide, and alerts in the US, with no key.
- A person can add a weather provider with their own key.
- Shared limits are counted for the whole install, forecasts are cached, and a source that runs out is passed over and tested back in, as search providers are.

## Out of scope

- Weather maps or radar images.
- Running an outside weather MCP program on the server. Weather is Keystone's own code, as Gmail and Calendar are (decision 0350).

## Constraints

- One server address serves everyone, so a free service's limits are the install's, not each person's.
- A position leaves the house only rounded, to the person's `location.decimals`.
- Open-Meteo's free service is for non-commercial use and asks for attribution under CC BY 4.0.
- Command connectors stay command-line only (decision 0310).

## What already exists

- Connectors: MCP over stdio or streamable HTTP, kept in each person's database, tools offered by name until loaded, policies per tool (`docs/architecture/connectors.md`).
- Gmail and Calendar as built-in connectors with their own transport (decision 0350).
- The search fallback's states and soft tests (P7-06), and the admin's providers for everyone or one person (P7-09).
- Location per message, rounded by `location.decimals` (P10-06).
- Free weather sources: Open-Meteo (no key; under 10,000 calls a day, 5,000 an hour and 600 a minute, non-commercial) and the US National Weather Service (no key, US only, with alerts).

## Decisions

| Decision | Why | Hard to reverse? | Owner |
|---|---|---|---|
| Settled. Default connectors follow the search pattern: the admin's for everyone, the admin's for one person, each person's own (the owner, November 28, 2026) | One pattern for everything the admin shares | No | the owner |
| Settled. Weather is a built-in connector: Open-Meteo by default, the National Weather Service for US alerts, keyed providers a person can add (the owner, November 28, 2026) | No outside program on the server, and no key needed to start | No | the owner |
| Assumed. In a chat held for sensitive content, weather works with coordinates only (the person's position from `get_location`, or their home place), never a place typed into the tool | It sends only rounded numbers and no words from the chat | No | the owner |

## Open questions

| Question | Owner | Blocks start? |
|---|---|---|
| Should weather work in a held chat at all? Assumed: coordinates only | the owner | No |
| Keys for OpenWeatherMap, Visual Crossing, WeatherAPI.com and Tomorrow.io, for the live check | the owner | No. It blocks the live check only |

## Log

- November 28, 2026: started and cleared in one round. Read `docs/architecture/connectors.md`, `google.md`, the location settings and the weather services' limits before writing.
