# P0-04. Private remote repo

Status: todo
Lane: core
Depends on: P0-02
Owner gate: the owner's go-ahead to create the private repo.
Built without the gate: All work continues in the local git repo and is pushed when the go-ahead comes.
Scope: Create the private repo once the owner gives the go-ahead and the name. Push main.
Proof: main is on the remote and a fresh clone passes `rebuild`.

See `docs/plan/PLAN.md` for the design this item delivers, and `docs/plan/PARALLEL.md` for lanes and gates.

## Plan and result

