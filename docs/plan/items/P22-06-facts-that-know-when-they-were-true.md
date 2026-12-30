# P22-06. Facts that know when they were true

Status: done
Lane: knowledge
Depends on: P22-02, P22-03
Owner gate: None.
Built without the gate: Everything.
Scope: `internal/knowledge/facts`, the ledger `memory_facts` and what compares a new fact with the known ones; `knowledge.Open` reads every store through it; the Memory screen says what was replaced, with Still true.
Proof: `go test ./internal/knowledge/...`: for the built-in store and Waymarks, a fact is taught and changed, and the old one is not given as current by a search, a page or a source; a bad answer or no model closes nothing; a sensitive fact is not said beside an ordinary page; a correction, a forgetting and a tap undo what they should.

See `docs/plan/SPEC-version-five.md`, section 1e, for what this item answers, and `docs/plan/PARALLEL.md` for lanes and gates.

## Built, December 30, 2026 (knowledge 025, decision 1113)
