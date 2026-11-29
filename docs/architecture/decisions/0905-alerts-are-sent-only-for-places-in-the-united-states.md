# 0905. Alerts are asked for only for places in the United States, with a user agent that names the software

November 29, 2026 · decided in P7-11

## The question

"`weather_alerts`: a place or coordinates in the US. Active watches and warnings. Outside the US it says there is no source." And the Weather Service "asks every caller to identify itself in the User-Agent header: `weather.user_agent`. The shipped value names the software only." How is "in the US" told, and what does the shipped value say?

## The decision

- **By the country geocoding gave** when a place was looked up: the states and the territories (US, PR, GU, VI, AS, MP, UM). **By rough boxes** otherwise: the lower 48 states, Alaska on both sides of the 180th meridian, Hawaii, Puerto Rico and the Virgin Islands, Guam and the Northern Marianas, American Samoa. Outside them the answer is "there is no source of weather alerts for this place", and nothing is sent.
- A point inside a box that the Weather Service refuses (400 or 404) is given the same plain answer, not a failure.
- The request is `GET {weather.nws_endpoint}/alerts/active?point=<lat>,<lon>` with `Accept: application/geo+json` and `User-Agent: {weather.user_agent}`, the point at the person's decimals.
- **The shipped user agent** is `Keystone/1 (self-hosted assistant; weather connector)`: the software, no address, no contact. The admin may add a contact of their own on their install. `verify`'s `weather` check refuses a shipped value with an `@`, `http` or `mailto` in it.

## Why

- The boxes keep a person far from the United States from having their rounded position sent to a US service at all; they take in a little of the neighbours, which the Weather Service answers with nothing.
- No contact is ever written in the public repo.

## What it costs

- A place just across a border may be sent and answered with nothing; a US place outside every box (a remote atoll) gets the plain answer. Geocoding by name gets both right.
