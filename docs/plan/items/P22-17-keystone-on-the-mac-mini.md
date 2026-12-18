# P22-17. Keystone on the Mac mini

Status: doing (core)
Lane: core
Depends on: nothing
Owner gate: Moving his own data: he makes the backup on the PC and types its passphrase, restores it on the Mac, moves the tunnel, and sets the Mac never to sleep.
Built without the gate: Everything up to an invented person signed in on the Mac, with Keystone starting by itself after a restart.
Scope: Keystone builds, passes every check and runs on macOS on Apple silicon; start, watchdog and release scripts for macOS that match the Windows ones; a runbook for moving an install from one machine to another.
Proof: `go run ./tools/verify` is green on the Mac. An invented person backed up there is restored into a second data folder, signs in, and their chats and a stored secret work. After a restart of the Mac, Keystone is listening again with nobody touching it.

See `docs/plan/SPEC-version-five.md` for the step this item belongs to, and `docs/plan/PARALLEL.md` for lanes and gates.

## Why now

The owner said on December 18, 2026 that Keystone will run on the Mac mini. The local model is already there, a morning brief needs a machine that is always on, and the sandbox of phase 25 is built for the machine that runs Keystone. Moving before the fourteen days of daily briefs start means moving little; moving after means moving mail data and signing in to Google again.

This item is worked **on the Mac**, in a checkout of `main` there. The other items of phase 22 can be written on either machine.

## What is known, read on December 18, 2026

- `GOOS=darwin GOARCH=arm64 go build ./...` succeeds from Windows.
- There is a keeper for macOS, `internal/secrets/keeper_darwin.go`, and `_unix` or `_other` files for file locks, disk figures, MCP's standard input and output, and the browser's processes.
- No check has ever run on a Mac. The repo has no automated checks on any host, and `docs/plan/items/P13-04-backup-restore.md` says a restore "on macOS or Linux" was not run.
- Everything that starts and releases Keystone is PowerShell, in `tools/windows/`, described in `docs/runbooks/start-at-sign-in.md`.

## The work, in order

1. **Get to green.** Run `go run ./tools/doctor`, then `go run ./tools/verify -quick`, then `go run ./tools/verify`. Fix each failure whose cause is macOS: paths, line endings, file locks, the keychain, how the browser tool finds and stops Chromium. A test that is only for Windows already has `_windows` in its name; a test that fails here for another reason is a real finding.
2. **The keeper on a real Mac.** Store and read back an invented secret through the real keeper, not the one for tests. Say in the runbook what the person sees the first time (a keychain prompt, if there is one) and what happens when Keystone starts with nobody signed in at the screen.
3. **Start, watch, release.** `tools/macos/` gains what `tools/windows/` has: start in the background unless something already listens, a watchdog that starts it again (a launchd agent for the signed-in person), and the release with two kept builds, the smoke test before and after, the hold file, and switching back. The address is a parameter, as on Windows. Nothing of one install is written into a committed file.
4. **What a person's backup does not carry.** Read the code and list everything an install holds outside a person's folder: the install's own settings and keys, the model registry, the Google client, the tunnel. For each, say how it gets to the new machine. On the Mac the local model's address becomes this machine's own; that is a setting in the install's data folder, not a change in the repo.
5. **The runbooks.** `docs/runbooks/start-on-macos.md`, and "Moving to another machine" in `docs/runbooks/backup-and-restore.md`: the order of steps, `restore --check` before the restore, what to set again by hand from the list in 4, how to check the move worked, and that the old machine's Keystone is stopped before the new one serves the same person. Two Keystones must never act for one person at once.
6. **The proof**, with an invented person only.
7. **Finish as every item does:** the docs under `docs/architecture/`, a decision record for any choice that was not obvious, one journal entry, this item's status, and `STATE.md`.

## Stop and write it in STATE.md, do not guess

- Anything that needs the owner's password, his keychain, `sudo`, or a click on a system prompt.
- A check that could only pass by being loosened.
- Anything that would read or move the owner's real data, or change the Keystone that runs on the PC.
- A push that is refused. Leave the commits where they are and say so.

## Not in this item

- The owner's own move. It is his gate, and the runbook from 5 is what he follows.
- The sandbox (phase 25).
- Moving Waymarks or the model service.

## Plan and result

Worked on the Mac mini itself, in a checkout of `main`, on December 18, 2026: macOS 27.2 on Apple silicon, Go 1.27.5 from Homebrew. No lane branch: the owner said to work on `main`, and one session works the item.

Plan, in the order of the work above:

1. Run doctor, the quick gate and every check, and fix what fails because this is macOS. Each fix is in the code or in a test that held an assumption of the Windows machine; no check's limit is changed.
2. Store and read back an invented secret through the keychain keeper, in a data folder made for it, and write down what is seen.
3. `tools/macos/`: `slots.sh`, `start-keystone.sh`, `install-watchdog.sh` (a launchd agent in the person's own `~/Library/LaunchAgents`) and `release-keystone.sh`, each the counterpart of its PowerShell script, with the address as a parameter. Proven by running them here on the test tenant: start, a stop the watchdog mends, a release, a switch back, the hold.
4. Read what an install keeps outside a person's folder, from the code, and list it with how each part reaches a new machine.
5. `docs/runbooks/start-on-macos.md` and "Moving to another machine" in `docs/runbooks/backup-and-restore.md`.
6. The proof with an invented person: backed up here, restored into a second data folder, signed in, chats and a stored secret read.
7. Docs, decision records, the journal entry, this item's status and `STATE.md`.

