# P7-09. The admin's providers for one person

Status: todo
Lane: agents
Depends on: P7-06
Owner gate: None.
Built without the gate: Everything.
Scope: The admin's providers gain `for` (everyone, or one person's id); the `tenant-admin` setting `web.general_off`; the candidates in three groups (the person's own, the admin's for that person, the general ones not switched off for them); state for the admin's providers kept in `data/admin/`.
Proof: The three groups are tried in that order. A provider for one person is never offered to another. A general provider switched off for a person is never tried for them. A person never sees the key of any of the admin's providers.

See `docs/plan/SPEC-web-search.md`, "Providers" and "Choosing a provider", for the design this item delivers; `docs/plan/PLAN.md` for the intent; and `docs/plan/PARALLEL.md` for lanes and gates.
