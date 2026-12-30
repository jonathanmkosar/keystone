# P22-02. The second sealed file, and one way to walk people

Status: done
Lane: core
Depends on: nothing
Owner gate: None.
Built without the gate: Everything.
Scope: `watch.db`, a second database in each person's folder for what Keystone gathers by itself, sealed, backed up, restored and drilled as the first is. `tenant.Install.Each`, the one way to do work for every person, and a check in `verify` that refuses a new loop written without it.
Proof: `go test ./internal/tenant`: the file is made when asked for, by eight handles at once too; another person's, or the first database, does not open in its place; sealing and backup carry it, and a damaged one leaves the chats open. A walk goes on past a person who fails, panics, is paused or does not open. The `one way to walk people` check refuses a new loop. The isolation drill keeps a mark in the second file.

See `docs/plan/SPEC-version-five.md`, step 1b and 1j, for what this item answers, and `docs/plan/PARALLEL.md` for lanes and gates.

## Built, December 30, 2026 (core 045, decisions 1108 and 1109)
