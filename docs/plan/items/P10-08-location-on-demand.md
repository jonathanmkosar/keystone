# P10-08. Location when the agent needs it

Status: todo
Lane: chats + interface
Depends on: P4-03
Owner gate: The owner's three assumed answers in the brief (asked once; the last known position for 6 hours; the composer control hidden).
Built without the gate: Everything, behind settings, provisional on those answers.
Scope: The `get_location` tool with its `ask` default and three-answer card; Settings → General → Location; the `location_request` stream event and the page's answer route; the last known position kept and expired; the fallbacks for a run with no page; `location.keep_for` and `location.composer_control`. Contract first. Touches the agents lane's approval policy (`approval.Default`): say so in the journal. Changes P10-06; a decision record says which parts of 0600 to 0603 still hold.
Proof: Every line of the spec's proof.

See `docs/plan/SPEC-location.md` for the design this item delivers; `docs/plan/PLAN.md` for the intent; and `docs/plan/PARALLEL.md` for lanes and gates.
