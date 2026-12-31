# P28-01. A copy of a whole memory

Status: provisional
Lane: knowledge, interface (and the iPhone app's repo)
Depends on: P6-09, P6-13, P22-06
Owner gate: he saves one copy and keeps the passphrase
Scope: One file with everything Keystone remembers for a person, sealed with a passphrase, in the open Portable Memory format, saved and brought in from the Memory screen. An export loses nothing.
Proof: `go test ./internal/memfile ./internal/knowledge/portable`, `go test ./internal/turn -run Copied`, `web/app/test/copyWords.test.ts`.

See `docs/plan/SPEC-version-five.md`, "memory as a plug-in", part 4, and `docs/architecture/memory-copy.md`.

## Built, December 30, 2026 (knowledge 027, decision 1124)

The file, both ways, and the web's cards. A person can also change stores with it. The iPhone's follows in its repo. Tests run on the Mac; the code is plain Go with nothing of one system in it, and Windows builds it, but its tests were not run there.
