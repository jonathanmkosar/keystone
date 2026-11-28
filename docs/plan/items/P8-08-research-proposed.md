# P8-08. Research proposed in the middle of a reply

Status: todo
Lane: agents
Depends on: P8-07
Owner gate: None.
Built without the gate: Everything.
Scope: The `propose_research` tool, always asking, ending the step with the card; the standing instruction that tells the agent when to propose.
Proof: `propose_research` shows the card and ends the step, and is never run without asking.

See `docs/plan/SPEC-research-suggested.md`, "Proposed in the middle of a reply", for the design this item delivers; `docs/plan/PLAN.md` for the intent; and `docs/plan/PARALLEL.md` for lanes and gates.
