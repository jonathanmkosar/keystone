# P2-07. Password and devices

Status: done
Lane: core, interface (and the iPhone app's repo)
Depends on: P2-02
Owner gate: none
Scope: Asked for by the owner on December 31, 2026. A person changes their own password, sees where they are signed in, and signs one device or all the others out. A phone that is signed out takes no more notices.
Proof: `go test ./internal/signin ./internal/api -run 'Devices|Account|DeviceWords|EndsItsNotices'`, the isolation drill, `web/app/test/accountWords.test.ts`.

See `docs/architecture/signin.md`, "The person's own account".

## Built, December 31, 2026 (core 047, decision 1126)
