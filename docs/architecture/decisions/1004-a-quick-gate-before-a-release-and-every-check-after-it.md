# 1004. A quick gate before a release and every check after it, with two builds kept and one live

December 2, 2026 · decided by the owner, after the release of P10-21 and P2-06

## The question

A release waited for every check: 50 of them, one after another, seven to nine minutes, and on December 2, 2026 three such runs for one release, one red from the shell it ran in and one red on a timing budget seven milliseconds over. The owner asked for quick tests before a release, the release, tests after it, and a fix if those fail; then for two builds, A and B, with a way back to the one that was running, and named the danger: two builds racing on the same data. What waits for what, and how is there a way back without a race?

## The decision

**Before a commit and before a release, the quick gate. After every release, every check.**

- The quick gate is `go run ./tools/verify -quick`: the build, vet, the tests, the checks that read the tree (settings registry, plan items, state, docs, no secrets), and tenant isolation, the fixed rules and no keys in output. Those last three, and no secrets, are never left for later: a test holds the quick gate to them.
- Every check, `go run ./tools/verify`, runs once on a finished item before it is handed to the integrator, and again after each release.
- A red full run after a release comes before any other work. It is put right on a full run: while the last full run on record is red, the quick gate does not pass. The fix is released on a full green run, or the release is switched back.

**Two builds are kept, and only one is ever started on the data.**

- `bin\a\keystone.exe` and `bin\b\keystone.exe`; `bin\live.txt` names the live one. A release builds beside the live server, proves the build on a data folder of its own that holds only the test tenant (`go run ./tools/smoke -candidate`), moves it into the slot that is not live, stops the live build, starts the new one and asks the live server the questions that need no sign-in (`go run ./tools/smoke -address`).
- A build that fails before the switch never touches the live server. One that fails its smoke test after the switch is switched back by the script, when it carried no migration.
- `-SwitchBack` starts the other slot again: the build that was live before.
- A release that carries a migration copies the databases first, with the server stopped, and switching back from it means putting that copy back.

## Why

- **The wait bought little.** Most of the seven minutes is the test suite run a second time for the offline check, and the feature checks that a small change cannot reach. Go already runs again only the tests of packages a change reaches. What the full run finds that the quick gate does not is found a few minutes later instead, on a server the household can be switched off of in seconds.
- **The checks that guard the fixed rules do not move.** A leak between people or a key in output is not something to find after a release, so those stay in the gate, and a test fails if one is taken out.
- **One live build means no race.** Two builds serving the same data at once would both run the scheduler and the job runner: a scheduled task could fire twice and a queued turn be taken by both. A standby mode that runs no background work until promoted would be a large change to the server for a household's one machine, and would not help with migrations. Stopping one build and starting the other takes a few seconds, and a turn in flight is kept in the database and resumes.
- **The new build is proven away from the live data.** It signs the test person in and reads their database on a folder made for the purpose, so a build that cannot start, cannot open a database or cannot sign anyone in is found before the switch.
- **A red full run holds the gate** so that the rule does not rest on someone remembering it. On December 2 a rule that rested on memory, run verify from PowerShell, was forgotten.

## What it costs

- A fault only the full run finds is live until that run ends, seven to nine minutes, and for as long as the fix or the switch back takes.
- **A migration cannot be switched back without loss.** A database that has been through a migration is refused by a build that does not know it: the earlier build stops as it starts (tried on December 2, 2026). Going back means restoring the copy made before the switch, and everything written since is lost. The script refuses a plain switch back after such a release and names the copy; it never restores by itself.
- The copy before a migration is every database, about 130 MB on the owner's install today, made while the server is stopped; the newest three are kept.
- Each release leaves the build before last behind for good. Two releases in a row leave nothing older to switch to.
- The live smoke test signs no one in, because smoke holds no person's password. A fault that only a signed-in person on the live data would meet is left to the full run and to the person.
