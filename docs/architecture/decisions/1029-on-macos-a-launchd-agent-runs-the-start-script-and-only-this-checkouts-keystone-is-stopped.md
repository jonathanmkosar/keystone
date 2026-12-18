# 1029. On macOS a launchd agent runs the start script, and only this checkout's Keystone is ever stopped

December 18, 2026 · decided in P22-17

## The question

`tools/macos/` has to do what `tools/windows/` does: start Keystone in the background, start it again when it stops, and release a build beside the live one with a hold that keeps the watchdog off while the server is down on purpose. macOS has launchd, which can keep a program alive by itself. How much of the Windows design is kept?

## The decision

**A launchd agent for the signed-in person runs `start-keystone.sh --watch` at sign-in and every two minutes.** It is the Windows scheduled task again: the script starts Keystone only when nothing listens on the address and no hold file is there. The agent's file is written to `~/Library/LaunchAgents` by `install-watchdog.sh`, since it holds the install's address and the checkout's folder; nothing of an install is in the repo. `AbandonProcessGroup` lets the server outlive the script that started it.

**launchd does not keep the server alive itself** (`KeepAlive`). A release stops one build and starts another under a hold, a restore keeps the server down for minutes, and a person starts it by hand with the same script. One script that decides whether to start, read by launchd and by people, is one place for that rule, and the same place as on Windows.

**An agent, not a daemon.** A daemon starts with the Mac, before anyone signs in, and needs `sudo` to install. The master key is in the login keychain, which opens at sign-in, so a server started before then could not read it.

**Only a Keystone of this checkout is stopped**, one whose program is in the checkout's `bin` folder, as the system reports it. When another program holds the port, the release names it and stops nothing. The Windows script stops whatever listens on the port.

**The server is asked to stop**, with the signal Ctrl+C sends, and is ended after ten seconds if it has not. `keystone serve` now also closes down on the end request macOS sends at sign-out and shutdown, which before ended it at once.

## Why

- The two systems' runbooks read alike, and the hold, the slots and the smoke tests mean the same on both.
- Stopping a stranger's program because it holds a port is a surprise nobody wants on the machine they also work at.

## What it costs

- **Keystone starts when the person signs in, not when the Mac starts.** With FileVault on there is no automatic sign-in, so after a restart or a power cut Keystone is down until someone signs in at the Mac. `docs/runbooks/start-on-macos.md` says what the choices are; which one is taken is the owner's.
- A server that stops is back within the watchdog's interval, two minutes as shipped, not at once as `KeepAlive` would have it.
- A server started some other way than from the checkout's `bin`, such as `go run ./cmd/keystone serve`, is not recognised as this checkout's, and a release refuses to stop it.
