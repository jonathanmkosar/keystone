# P8-10. Research and the local machine

Status: todo
Lane: models
Depends on: P14-06
Owner gate: The owner's assumed answer on local slots.
Built without the gate: Everything, provisional on that answer.
Scope: `research.local_slots`: research calls to local models counted for the person at once; a part past the limit goes to the next step of the ladder, as when the local machine is down, and never waits.
Proof: With one slot, a second local call of a research task goes to the next step and never waits, and live chat on the local model is answered while research runs.

See `docs/plan/SPEC-research-suggested.md`, "The local machine", for the design this item delivers; `docs/plan/PLAN.md` for the intent; and `docs/plan/PARALLEL.md` for lanes and gates.
