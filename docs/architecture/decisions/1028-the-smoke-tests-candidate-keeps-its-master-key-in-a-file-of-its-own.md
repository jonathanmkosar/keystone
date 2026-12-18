# 1028. The smoke test's candidate keeps its master key in a file of its own

December 18, 2026 · decided in P22-17

## The question

Before a release goes live, `go run ./tools/smoke -candidate` starts the new build on a data folder of its own that holds only the test tenant (decision 1004). The build encrypts that person as it starts, and for that it takes the install master key from the system's keeper, since the new data folder names none.

On Windows that leaves nothing: DPAPI stores nothing for a wrap. On macOS the keeper is the login keychain, and it keeps what it is given. A candidate on a Mac with no master key yet would make the real one, as a side effect of a test. A candidate started where the keychain is locked, over a remote shell with nobody signed in at the screen, could not start at all, and the release would stop. The test data would also be sealed under the key that guards real people.

## The decision

**The candidate is started with `--keeper file` and a profile folder of its own**, beside its data folder under the system's temporary folder: `AppData`, `XDG_CONFIG_HOME` and `HOME` point there, as verify's backup check already does for the binaries it starts. The key file is made there and removed with the folder. This is so on every system, not only on macOS.

**`keystone serve` takes `--keeper system|file`**, with the meaning `tools/tenant --keeper` has: where an install with no master key yet keeps one. An install that has one keeps it where `keystone.json` says, whatever the flag.

## Why

- A test before a release should need nothing of the machine but a free port, and leave nothing on it.
- One behaviour on every system is simpler to reason about than a candidate that uses the key store on one and a file on another.

## What it costs

- **The candidate no longer goes through the system's keeper.** On Windows it did, through DPAPI. The keepers are still run for real by their own tests: `TestDPAPIKeeper` and `TestAVaultUnderDPAPI` on Windows in every test run, and on a Mac `TestKeychainKeeper` and `TestAVaultUnderTheKeychain` when asked for with `KEYSTONE_TEST_KEYCHAIN=1`. The live server, which the smoke test asks straight after the switch, uses the real keeper.
- `serve` has one more flag.
