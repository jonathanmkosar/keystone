# For any agent working on Keystone

This file is where you start, whatever tool you are: Codex, Claude Code, Cursor or another. It points to the real instructions and does not repeat them.

## Start here, in this order

1. `docs/plan/STATE.md`: where the work stands, what each lane does next, and what is waiting on the owner.
2. `docs/plan/LOOP.md`: the loop you repeat. One pass finishes one work item.
3. `docs/plan/PARALLEL.md`: the lanes, the owner gates, and what to do when a question comes up. The short version: never wait. Write the question in `STATE.md` with a recommended answer, build what does not rest on it, and move on.
4. `docs/plan/PLAN.md`: the intent. When code and the plan disagree, the plan wins until a decision record changes it.

Then run:

    go run ./tools/doctor

It prints the state, whether the build is healthy, the next item each lane can pick up, and what is in flight: work a stopped session left on a lane branch or in a worktree. If anything is in flight, finish it first: "Resuming after a stop" in `docs/plan/LOOP.md`, with the brief in `docs/plan/LANE-BRIEF.md`. The item files are in `docs/plan/items/`.

## The branch

Work happens on the `main` branch of this repo. On December 15, 2026 the owner had `reboot` merged into `main`, and then said to work on `main` with no other branches. `reboot` is no longer used: nothing is committed to it and nothing is cut from it. Open a pull request only when he asks.

`main` is the only branch that lasts. An item may have a short branch of its own, cut from `main` in its own worktree and named as `docs/plan/LOOP.md` says. The integrator deletes that branch, here and on `origin`, and removes its worktree on the day it is merged. No other branch is made: no `reboot`, no version branch.

The earlier Python Keystone is no longer in `main`'s files; it is in `main`'s history, at commit `f080883` and before.

## Rules that are easy to break

- Put no agent or AI attribution in a commit message or author. Commits are authored as the owner.
- The repo is public. Invented data only: no real names, addresses, accounts, emails or documents in code, fixtures, tests or the journal. The owner's name and other personal details stay out of every file, the plan and the briefs included: write "the owner". A value that belongs to one install or one person (an account name, an address, a time zone, a key) is never a constant in a committed file: it is a setting whose committed default is neutral, and the real value lives in that install's own data folder, which git ignores. The repo's address is in `.git/config`, not in any file. Older files had personal details replaced by stand-ins on December 15, 2026: "the owner" for a name, and `America/Winnipeg` for a time zone. No keys or tokens anywhere. `verify` scans for both.
- A value someone might change is a setting in `settings/<lane>.json`, not a constant in code.
- Nothing is committed or released with a red quick gate, `go run ./tools/verify -quick`. Every check, `go run ./tools/verify`, runs once before an item is handed to the integrator and again after every release; a red run after a release comes before any other work: fix it and release the fix on a full green run, or switch back (decision 1004). Never weaken a check to get to green.
- The four fixed rules in `PLAN.md` cannot be switched off by any setting, and no check on them may be loosened.
- Prefer plain functions and data over class hierarchies.

## Each pass

    You work the <lane> lane. Read docs/plan/STATE.md, your lane's latest journal entries,
    docs/plan/PLAN.md and docs/plan/PARALLEL.md. Run the doctor tool. Do the next work item
    in your lane as far as it can be built today, then finish with verify, docs, journal
    and status.

Finish every item the same way: tests, `go run ./tools/verify`, the part's doc under `docs/architecture/`, a decision record for any choice that was not obvious, one journal entry in `docs/journal/` named by date, lane and number, the item's status, and `STATE.md`.

## Where things stand on handoff, November 24, 2026

- Done: P0-01 to P0-03 (layout, settings registry, scripts, stack decisions), P2-01 to P2-04 (tenants, sign-in, secrets, audit log and tenant settings), P3-01 and P3-03 (the model seam and the fake provider), P4-02 (the chat record) and P6-01 (the knowledge store interface). `verify` is green, 23 of 23, on Windows 11 with Go 1.26.
- Ready now: P2-05 (the API shell), P3-02 (model registry), P6-02 (built-in knowledge store), P6-03 (Waymarks adapter). P2-05 unblocks the most: P4-01, P4-03 and P3-09 wait on it.
- The store is `modernc.org/sqlite`, the same driver and version Waymarks uses (decision 0003). Follow Waymarks' choices unless a decision record says why not.
- The look is decided. `design/README.md` has the mark and every colour. `design/screens/` has the mockups as reference markup. Build the interface from the tokens, and treat screens marked as drafts as provisional.
- The earlier Python Keystone on `main`, and the owner's later "New Keystone", are sources to borrow from: durable jobs and queued turns, web search with approvals, voice dictation, the local model gateway client, approval cards.

## What only the owner can do

Listed in `STATE.md` under "Waiting on the owner". Do not guess a key, a sign-in or an approval. Build what the item says can be built without it, and mark the rest provisional.
