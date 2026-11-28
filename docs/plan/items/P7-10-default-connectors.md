# P7-10. Default connectors for everyone or one person

Status: todo
Lane: agents + interface
Depends on: P7-06
Owner gate: Approval of the settings mockups (P1-07), for the screens only.
Built without the gate: The server side in full; the screens from the drafts, provisional.
Scope: The admin's connectors with `for` (everyone or one person) in `data/admin/` and their tokens in the install vault; `connectors.general_off`; `tools/admin connector add` for command connectors; a chat offered three groups; reserved names; the pool keyed by person and connector; install-wide limits on an admin connector, using P7-06's states and soft tests generalized to any shared service, with a reserve. Screens: a person's Connectors and Operations rows; the admin's Connectors (general and for a person) and Operations rows. Uses the admin account's storage from P15-01's rework.
Proof: Every Part 1 line of the spec's proof.

See `docs/plan/SPEC-connectors-and-weather.md`, Part 1, for the design this item delivers; `docs/plan/PLAN.md` for the intent; and `docs/plan/PARALLEL.md` for lanes and gates.
