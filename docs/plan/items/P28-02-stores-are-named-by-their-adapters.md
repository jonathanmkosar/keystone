# P28-02. Stores are named by their adapters

Status: done
Lane: knowledge
Depends on: P6-06, P12-06
Scope: Waymarks' name leaves the shared code. A `verify` check counts where it is still named, and the list may only shrink.
Proof: `go run ./tools/verify`, the check "stores by their adapters"; `go test ./tools/verify -run Store`.

See `docs/plan/SPEC-version-five.md`, "memory as a plug-in", part 2. Part 1, one script that sets up Waymarks for a person, is covered by P12-06, which does it with nothing to run.

## Built, December 30, 2026 (knowledge 028, decision 1125)

The check, in the quick gate, and `knowledge.Describe`, through which an adapter says what is special about it. The names left are listed with their reasons in `tools/verify/storenames.go`.
