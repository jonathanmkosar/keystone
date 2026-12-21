# 1070. Tests meet a real Waymarks only when asked to

December 20, 2026 · decided in the knowledge lane, building P12-01

## The question

The Waymarks adapter passed its contract against a fake Waymarks written from Waymarks' API reference, and had met a real one only in the owner's own use. P12-01 asks for it to be proven on a real instance. `verify` must pass offline, with no key and nothing installed but Go, and a Waymarks binary is not part of this repo and must not become one.

How does a test meet a real Waymarks without the ordinary run ever needing one?

## The decision

**The tests that need a real Waymarks are ordinary Go tests that skip unless an environment variable names one.**

- `KEYSTONE_WAYMARKS_BIN` is the path of a Waymarks binary. A test given it makes a throwaway instance for itself: `init` into a folder of its own, `serve` on a port the system picks on 127.0.0.1, invented principals and tokens held in memory, and the folder removed at the end. The adapter's contract suite needs an empty store for each check, so it makes one instance for each.
- `KEYSTONE_WAYMARKS_ADDRESS` with `KEYSTONE_WAYMARKS_ADMIN_TOKEN_FILE` name a test instance that is already running, and a file holding an administrator's token for it. The wiki jobs' tests take either. They write under space names of their own, stamped with the time, so a standing instance can be used again.
- With none of them set every such test skips, and `go test ./...` and `verify` are as they were.
- What runs on the real one is the same code as on the fake: the contract suite's harness, and for each of the adapter's own tests a twin that calls the same checks. A difference between the two is then a fault in the fake or in the adapter, and is fixed in both with a test.

The commands are in `docs/architecture/knowledge-waymarks.md`.

## Why

- **The same checks, not a second set.** A separate suite for the real store drifts from the fake's, and then the fake proves nothing about the real one.
- **A binary, because a fresh store per check is what the contract needs.** A standing instance cannot be emptied through its API: sources are never deleted. Starting one takes about a tenth of a second.
- **A standing instance for the jobs' rounds**, because that is how the owner's own will be met, and because a person can look at it afterwards.
- **An environment variable and not a build tag.** The tests are always compiled, so they cannot rot unnoticed, and a skipped test says in its own words how to run it.

## What was set aside

- **Building Waymarks from its repository inside the test.** It would put the repository's address in a committed file, and need the network.
- **A recorded session played back.** It proves the adapter against a recording, which is what the fake already is.
- **A `verify` check.** `verify` passes offline on a machine with nothing but Go.

## What follows

- Nothing of Waymarks' source is in this repo: only the shape of its calls, in the fakes.
- The real runs are by hand, before a release that touches the adapter or the wiki jobs. The journal entry for such an item says which ran.
