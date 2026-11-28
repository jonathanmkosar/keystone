# P7-08. Web search screens and monitoring

Status: todo
Lane: agents + interface
Depends on: P7-06, P7-09, P15-02
Owner gate: Approval of the settings mockups (P1-07), for the screens only.
Built without the gate: The server side in full; the screens from the drafts, provisional.
Scope: Watching in Operations, changing in settings. Routes for a person's own providers, and for the admin's (general and for one person; keys written and never returned). A person's Settings → Web search (their own, and the admin's they get by name) and their Operations rows. The admin's Providers → Web search → General, A person → Web search, and the admin's Operations rows, each out or refused row linking to its settings. The step row naming a provider that was not the first tried.
Proof: A person manages only the providers they added and sees the admin's by name only. No route returns a key. Operations shows each provider's state, quota left and searches, and the admin's figures equal the audit log's counts.

See `docs/plan/SPEC-web-search.md`, "Records and screens", for the design this item delivers; `docs/plan/PLAN.md` for the intent; and `docs/plan/PARALLEL.md` for lanes and gates.
