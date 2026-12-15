# P7-12. Weather with a key

Status: todo
Lane: agents
Depends on: P7-11
Owner gate: The owner's keys for OpenWeatherMap, Visual Crossing, WeatherAPI.com and Tomorrow.io (live check only).
Built without the gate: All four, proven on stand-ins.
Scope: OpenWeatherMap, Visual Crossing, WeatherAPI.com and Tomorrow.io as weather sources a person or the admin adds with a key, each with its limits as an admin or own connector's, tried in order with the default; requests and limits checked against current documentation and recorded in a decision record.
Proof: Each provider's request and answer on a stand-in; its limits move it through the states; the live check with the owner's keys.

See `docs/plan/SPEC-connectors-and-weather.md`, Part 2, "Sources", for the design this item delivers; `docs/plan/PLAN.md` for the intent; and `docs/plan/PARALLEL.md` for lanes and gates.
