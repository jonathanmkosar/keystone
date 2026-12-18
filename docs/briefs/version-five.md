# Brief: Keystone version five

Type: new (built on the reboot)
Requester: the owner
Owner: the owner
Status: clear, with answers assumed (marked below). Nothing open blocks a plan.
Last updated: December 17, 2026

The thinking behind this brief is in the owner's thesis (what and why; his private notes, kept outside this repo) and `docs/briefs/version-five-heart.md` (how the middle works). The workflows are drawn in `docs/briefs/version-five-workflows.md`. This brief turns them into one piece of work that can be planned.

This is the public copy, and the working one. The owner's name and other personal details are left out on purpose; keep them out when editing.

Rules this brief is checked against: Keystone's own, `AGENTS.md` and the four fixed rules in its `PLAN.md` (tenant isolation; side effects only under the approval policy; sensitive content only to local or trusted models; every model and tool call recorded).

## The ask

The owner, December 11 and 12, 2026:

- "I do think I'm going to make a 5th version here and be methodical. But I want to really reuse a lot of reboot. I want to reuse the app. So let's just figure out what we're building here and see what we need to take over from the reboot so we don't waste time."
- "If you ask me what we're building, it's something that's intelligent, assistant, that proactively watches and thinks and plans and makes your life better."
- "One instance of this can handle different users, so like I can login, have all my data, and it doesn't go over to [another person in the house]... I wanna have that off the bat."
- "I do wanna keep things simple if possible."
- "This makes stuff too and we should have... a set of stacks or patterns so a website, documents like pdf and markdown and eventually call on their behalf."

## The problem

The owner has built four Keystones, and none of them became the assistant he uses every day. Each has the workspace and the tools; none has the part that watches, remembers what he intends, and brings him what matters without being asked.

## Why now

The reboot's workspace is largely built, so the missing part can be added instead of starting over. Without a written scope, a fifth version risks being the largest restart yet: the thesis now covers a loop, five kinds of memory, kits for making things, phone calls, several people, and a merged Waymarks.

## Done looks like

One goal, decided by the owner on December 14, 2026: the whole loop, built to completion. There is no "first piece" that ships while the rest waits. The work is still built and checked in ordered steps, and none of them is called done on its own. Each workflow below is drawn in `docs/briefs/version-five-workflows.md`.

**Before step 1: the repo is ready**

- The Keystone repo's rules, loop and state file say `main`, and no file tells an agent to work on `reboot`.
- This brief, `docs/briefs/version-five-heart.md` and `docs/briefs/version-five-workflows.md` are in this repo, where the agents that build from them can read them, with personal details left out.
- The repo's `PLAN.md` and `STATE.md` describe this goal and its six steps, with an item file for each piece of work.

**Watch, orient, decide**

- Every morning at a time the owner sets, a brief reaches his phone, written from his real Gmail, Calendar and open promises. A day with nothing worth saying gives a short brief that says so.
- Each item in the brief has buttons: done, dismiss, stop suggesting this. What he taps changes later briefs.
- He can open a page that lists what Keystone believes he is trying to do and has promised, and correct it.
- New mail and calendar changes are collected as they arrive, in his own signal inbox, and the brief is written from that inbox.
- During the day it interrupts him only for an approval card or something due that day (assumed); everything else waits for the brief.

**Gate and act**

- The Yahoo roster errand runs end to end, once on the local model and once on Claude, with the password typed by the harness and never seen by a model, and with no approval card, because "set my lineup" covers it.
- If the errand wants to do something he did not ask for that cannot be undone (a person, a site or a deletion he did not name), one card goes to his phone and the rest of the work carries on.
- After any errand, the report lists each thing it did with how to undo it, or says plainly that it cannot be undone.
- A message sent while it is working changes what it does at the next step. He can choose instead to have it wait its turn, or to stop the work and start over.
- If it repeats the same step with the same result, or is refused three times in a row, it stops and tells him instead of running on.
- Code the assistant wrote runs in a sandbox: it reaches only the files, sites and secrets its grant names.
- **Hooks.** He can add his own check before or after any tool call, for himself only. A hook can stop a call or add a note. It can never allow what the Gate refused. It runs in the sandbox and is recorded.

**Learn**

- What he taps on brief items changes later briefs. The assistant may turn itself down on its own and says so; it only ever proposes turning itself up.
- **Skills it writes.** When an errand has been done the same way twice, or he corrects it, it proposes a skill: a routine, a recorded browser flow or a script. He approves it once. After that it runs as code inside its grant, with no card each run. Any change to it asks again, and its cases must pass first.

**The repair loop**

- When something fails, it shows up in his problems list instead of disappearing. The same problem seen again raises a count.
- The deep pass sorts each problem by cause. A wrong memory it fixes itself and tells him. A site that changed it learns again. A wrong skill, prompt or setting it proposes a fix for, held until he approves and the cases pass.
- A bug in the harness it writes up with invented data, into a private backlog. Posting it to the public repo is his tap (assumed). It never changes its own code, the Gate, the vault or the fixed-rule checks.
- Cases run with every change: saved situations with what must happen in them, starting from the two drills. Every fix adds one.

**Memory**

- The harness reaches memory only through its store interface. No code outside an adapter names a memory system, and a check in `verify` fails if it does.
- One script sets Waymarks up for a person: it makes their key, puts it in their vault and connects it. Nothing is done by hand.
- A second memory system can be plugged in beside the first and read alongside it, with no change to the loop.
- Each fact says when it became true, when it stopped, what replaced it, who said it, and whether it was stated or worked out. A fact that has been replaced is kept and marked, and is erased only when the person asks for it to be forgotten. This is in place before the first morning brief is written, so a brief is never built on a fact that is no longer true.
- A person can export their memory and import it into another store.
- Two tests run on every store: export from one store and import into another with nothing lost; and change a fact, then show that the old one is never given as current.

**Proof**

- A second test person on the same install has their own brief and memory, and the isolation drill finds nothing of one in the other.
- He uses it daily for two weeks.

## Out of scope

- A rewrite in another language. Rust was considered and turned down on December 13, 2026.
- Strangers installing it; pairing (its spec is kept outside this repo and stays parked).
- Websites and small apps. Of the kits, only the document kit is in. (The sandbox is now in, because skills and hooks need it.)
- Phone calls made by the assistant.
- Bank and broker feeds, trades and money movement.
- More sources than Gmail and Calendar (news, budget, todos). They plug into the signal inbox afterwards.
- Building Waymarks into Keystone. Decided against on December 15, 2026: memory is a plug-in (see Decisions).
- The reboot's admin screens and the December sign-in spec (P16 to P21), both parked.

## Constraints

- **Budget:** a small credit for hosted models and a local model on a 64 GB Mac mini. Whether the credit is monthly is not known (see Open questions).
- **People:** one builder, with agents.
- **Machines:** Keystone runs on a Windows PC today. The Engine and Pippin are on the Mac mini, which may be off. Keystone already has a keychain keeper for macOS (`internal/secrets/keeper_darwin.go`), so moving it is possible.
- **Fixed rules** as above. Every new piece is per person.
- **The repo is public:** invented data only, no real names, addresses or keys.
- **What will change after launch:** the sources, the dial settings, the brief's time and contents, the kits, and which model does which job. Each is a setting or a Skill, not code.

## What already exists

- **The reboot** (this repo, 545 commits). It was built on branch `reboot` and has been on `main` since December 15, 2026, when the owner had `reboot` merged into `main`. Its state file says: "Phase: 4, the first usable chat... with the fake provider", with phases 14 and 15 (the model router, admin and views) being built and many live checks waiting on the owner. `docs/briefs/version-five-heart.md` section 7 gives every package a verdict.
- **Built in the reboot and unproven with real data:** the morning brief (a paused schedule, never run), the memory pass (facts extracted only by the fake model), the wiki jobs (all off), Gmail and Calendar (waiting on the owner's live check), the Yahoo sign-in card (merged, waiting on the owner's live check).
- **The December spec** `docs/plan/SPEC-one-sign-in-and-keys.md` (P16 to P21, not built): keys follow the person, so data opens only while the person is signed in. This conflicts with a watcher that works overnight (see Assumed).
- **Memory behind an interface.** `internal/knowledge` already has a store interface with two adapters, a built-in store and Waymarks. Today a person has one store, and each Waymarks is connected by hand. A fact is only text (`knowledge.Fact`); a source has a date and an origin. Keystone has no export of memory. Waymarks can give a zip of its pages and original files, and marks a source that another replaces; neither covers single facts. One test suite (`internal/knowledge/knowledgetest`) already runs against every adapter, and the two new tests belong there.
- **Keys behind a seam.** `internal/secrets` already has a `Keeper` interface (wrap and unwrap a key) with a keeper for each operating system's key store and one for a key file, chosen by the `secrets.keeper` setting. Today the install holds one keeper for everyone. The December spec adds slots: several wraps of one person's data key, one for each way that person can open it.
- **Passkeys.** The server side exists (`internal/signin/passkey.go`, the `signin.passkeys` settings). The web app has no passkey screens, and no passkey has been used in a real browser.
- **Earlier generations** had sources the reboot lacks: news, SimpleFIN budget, research dossiers, todos, mail watches.
- **Waymarks, the Engine, Pippin, Keystone for iPhone**, as described in the pairing brief, which is kept outside this repo.

## Terms

- **Version five:** the reboot with the heart added. Not a rewrite.
- **The heart:** the loop (watch, orient, decide, gate, act, learn) over five kinds of memory (Record, Knowledge, State, Vault, Skills).
- **Signal:** anything that wakes the loop: new mail, a calendar change, a timer, a finished job.
- **State:** rows for goals, promises, deadlines, watches and the dial.
- **Brief (the morning brief):** the one daily message where nearly everything the assistant noticed goes. Not this document.
- **The dial:** per kind of thing, how far the assistant may go: off, tell me, suggest, prepare, do and tell, do quietly.
- **Kit:** one fixed way to make one kind of thing (a document, a website, an app).
- **Person:** a tenant. One install serves several, and nothing crosses.

## Decisions

| Decision | Why | Hard to reverse? | Owner |
|---|---|---|---|
| A fifth version, methodical, reusing the reboot's app | The owner, December 11 | No | The owner |
| It stays in Go | The owner, December 13. A rewrite would undo "reuse the app"; Go is already memory-safe, and the time goes to models and websites, not Keystone's code. | Yes | The owner |
| Allowed by default. A request is its own approval (the mandate); only money always asks; everything is a setting, recorded and reported (`docs/briefs/version-five-heart.md` section 10) | The owner, December 13: no approval fatigue, and no coming back to find it did not do what was asked. Replaces reboot decisions 0221, 0351 and 0853. | Yes: it changes a guarded package and both drills | The owner |
| Besides money, one more thing always asks: something he did not ask for that cannot be undone (a person, a site or a deletion he did not name) | The owner, December 14. It is where a tricked agent would show up. | No | The owner |
| One goal: the whole loop built to completion, with skills it writes, hooks and the full repair loop in | The owner, December 14. No part of the loop is left for a later version. | No | The owner |
| The assistant has no name of its own for now. Everything is called Keystone. | The owner, December 15 | No | The owner |
| It is built on `main` of the Keystone repo, and `main` is the only branch work lands on. No `v5` branch is made and `reboot` is no longer used. One piece of work may have a short branch of its own, cut from `main` and deleted the day it is merged. | The owner, December 15: "lets continue working off main branch no other branches." Replaces his December 13 decision of a new branch from `reboot`. Every package and its history is on `main` since the merge. | No | The owner |
| The old branches are cleaned up: `reboot`, the lane branches already merged into `main` and the leftover agent work folders are removed; the seven branches with work not in `main` are kept as tags | The owner, December 15 | No: every removed commit is in `main` | The owner |
| This brief, the heart and the workflows live in this public repo with personal details left out. The thesis stays private. These copies are the working copies. | The owner, December 15 | Hard: what is pushed to a public repo stays in its history | The owner |
| Memory is a plug-in. The harness talks to memory only through its store interface and is tied to no one memory system; more than one can be plugged in. Waymarks stays its own program and is set up for a person by an onboarding script. This replaces the proposal to build Waymarks into Keystone (`docs/briefs/version-five-heart.md` section 9). | The owner, December 15: "keystone is extensible to memory so we plug and play" | No | The owner |
| Keystone proves itself to a memory system with a key per person, made by the onboarding script and kept in that person's vault | The owner, December 15. It is locked with the rest of that person's data and works the same for any memory system. | No | The owner |
| Each fact carries its own validity: true from, true until, replaced by, who said it, and whether it was stated or worked out. Old facts are marked as replaced, not erased, unless the person asks to forget them. It goes in before the morning brief. | The owner, December 17: yes to the recommendation. A brief built on old facts is one he would stop trusting. | Hard once there are many facts: one stored without this cannot be given it later with certainty | The owner |
| Memory is proven two ways, on every store: an export and import that loses nothing, and a changed fact whose old value is never given as current | The owner, December 17: yes to the recommendation | No | The owner |
| Working while a person is away is possible only with that person's explicit approval: a switch per person, off until they approve it on a screen that says what it gives up (the machine keeps their key). Without it, nothing of theirs opens while they are signed out. | The owner, December 15: "allow for ability with explicit approval". It settles the conflict between the December 4 lock and a watcher that works overnight. | Hard, once a person's data is sealed one way | The owner |
| Nothing that belongs to one install or one person is a constant in a committed file. The Go module is named `keystone`, the repo's address is only in `.git/config`, the time zone in old files is a stand-in, commits are authored by a neutral name, and the history before December 15, 2026 was rewritten to match. | The owner, December 15: "do not commit any constant, always put them in config" | Yes: the history rewrite cannot be undone on the public repo | The owner |
| Passkeys are set up in the app: a person adds, names and removes their own, and may have several (a phone, a laptop, a hardware key). They are proven in real browsers before anyone relies on them. | The owner, December 15: "we should have passkey setups as well" | No | The owner |
| Bring your own key. Where and how a person's key is kept is that person's choice, through one seam: each way of holding the key is a kind that plugs in (a passkey, a passphrase, a recovery code, a key file at a place they choose, an outside key program), and a new kind is added without touching the rest. A person may hold several, any one of them opens their data, and the screen says where each one lives. | The owner, December 15: "we should be able to store a key where and how, so you can bring your own key". Read here as the key that locks a person's data, not a model provider's key. | Hard, per person: data sealed under a key only they hold is lost if every copy of it is lost | The owner |
| Several people on one install from the start, with no crossing | Much harder to add later | Yes | The owner |
| Proactive at heart: one daily brief, silence by default | The thesis; research on false alarms | No | The owner |
| Secrets never reach a model; sensitive content only the local model | Thesis section 6 | Yes | The owner |
| Banks through feeds, money moved only by his own tap | The banks' terms changed in late 2026 | No | The owner |
| Him first, then his household, then others | December 11 | No | The owner |

## Assumed

Recommended earlier and not answered. The brief proceeds on these unless the owner says otherwise.

| Assumed | Why |
|---|---|
| The morning brief is the first step of the one goal | It is the smallest piece that uses the whole loop, and every earlier generation stopped short of it |
| "One goal" means the harness: the loop complete. Websites, apps, calls, bank feeds and more sources come after. | He asked about "what we're building for the harness" |
| During the day only approval cards and things due that day interrupt him | Silence by default (the thesis) |
| Harness bugs are written to a private backlog; posting one to the public repo is his tap | The repo is public and his record is not |
| Of the reboot's unfinished work, only what the first brief needs is finished: the Gmail and Calendar live checks, the local-model check, and the model router. The rest is parked, not dropped. | The bottleneck is use, not code |
| The phone reaches Keystone from outside over a private network; Cloudflare is only for pages meant to be public | Recommended December 15 and not answered. Cloudflare can read what passes through its tunnel. |
| The shared sign-in does not reach the admin account, which keeps its own password | Recommended December 15 and not answered |
| Sealing a person's Waymarks under their key gives up its Markdown files and git history on disk; an export the person runs while signed in replaces them | Recommended December 15 and not answered |
| Backups the machine can open are destroyed when a person moves to their own key, and replaced by backups sealed under that key | Recommended December 15 and not answered |
| With several memory systems plugged in, one named store takes writes and all are read | Recommended December 15 and not answered |
| The export file uses MacPaw's Portable Memory format (MIT, version 1.2), as a plug-in that can be swapped, read and written by Keystone's own Go code, and sealed with the person's key because the format itself is not encrypted | Recommended December 17; he asked whether it works on Windows. It is plain files and its spec allows any language, but its own tests run only on Linux and macOS, so ours must run on Windows. There is no agreed standard for memory yet, only drafts. |
| Strangers and pairing are decided now (the pairing brief holds the decisions) and built after this goal | Recommended December 15 and not answered |
| No graph database | SQLite with links is enough at one person's scale |
| Public websites, when they come, go to Cloudflare | The tunnel is already there. The November draft said AWS. |
| Sensitive screens on the phone need a private network, not the Cloudflare tunnel | Cloudflare can read what passes through its tunnel |

## Risks

- **Scope.** This could become the biggest Keystone yet. -> The first piece is one brief from two sources, and everything else is listed out of scope.
- **Building without using.** The reboot's own review named this. -> "Done" includes two weeks of daily use, and the live checks he owes come first.
- **The local model is too weak** to triage mail or drive a browser. -> The Yahoo errand on Qwen is the first test; the answer decides what runs where.
- **Asking less lets a tricked agent do more.** -> The mandate comes from his words only and outside content cannot widen it; money always asks; an undo list; the tricked-agent drill is rewritten to attack the mandate.
- **One goal is a large goal.** It now holds the whole loop: the signal inbox, the mandate, steering, the undo list, the breakers, the sandbox, skills, hooks and the full repair loop. -> It is built in ordered steps, each checked before the next: (1) the signal inbox and the brief; (2) the mandate, the undo list and the breakers with the Yahoo errand; (3) steering; (4) the sandbox; (5) skills it writes, and hooks; (6) the repair loop's sorting and fixing. The problems list and the cases start in step 1 and grow with each step. Daily use starts after step 1, not at the end.
- **The sandbox has not been researched.** Skills as scripts and hooks both wait on it, and the right choice differs between Windows and the Mac. -> Research is the first task of step 4 and can start alongside step 1. Skills that are routines or recorded browser flows do not need it.
- **A hook or a self-written skill becomes a way around the Gate.** -> A hook can only stop or note, never allow. A skill runs inside its grant, and the Gate checks every call it makes like any other.
- **A wrong or noisy brief** teaches him to ignore it. -> Silence by default, a count of dismissed items, and a "too much" button.
- **Data crossing between people** in a new loop. -> Every loop opens one person at a time, and the isolation drill grows with each piece.
- **The key on the machine overnight.** -> The switch is per person, the screen says what it gives up, and disk encryption sits beneath it.

## How we will prove it works

- Fourteen days of briefs, with how many items he acted on, dismissed and muted.
- The Yahoo errand's audit trail on both models, showing no secret in any model call.
- The isolation drill passing with two test people across Record, State, the brief and the vault.
- The tricked-agent drill passing with a planted instruction in a test email.
- The cases passing on every change, with one case added for each fix.
- A test errand that loops on purpose is stopped by the breaker and appears in the problems list.

## Release and sign-off

The owner signs off. It ships through the Keystone repo's own gates (`verify`, the drills) on `main`. Work that is not finished stays behind a setting that is off, as the repo's loop already requires, so `main` can be released at any commit.

## Open questions

| Question | Owner | Blocks start? |
|---|---|---|
| Is the lock itself (a person's data closed while they are signed out, with passkey setup and bring-your-own-key) built inside this goal, or straight after it? Recommended: inside, as its own step once the first brief is in daily use, so the brief is not delayed and the new stores are sealed before there are many of them. | The owner | No: step 1 does not rest on it |
| Which key kinds are built first. Recommended: passkey, passphrase, recovery code and key file; the outside key program after them, and set up only by whoever runs the install, since it runs a program on the machine. | The owner | No |
| Does the Engine keep prompts and answers today? Its code has to be read to know. | To read | No |
| Is the hosted-model credit monthly, and is there a date for the first real brief? | The owner | No |
| Which machine runs it: the PC it is on, or the Mac mini? **Answered December 18, 2026: the Mac mini.** | The owner | No |
| Which sandbox, on that machine | To research in step 4 | No |
| How the mandate is written from his words, and how much of the check is code and how much a model | To prototype in step 2 | No |
| Whether the local model can sort mail and drive a browser well enough | The Yahoo errand in step 2 answers it | No |
| How deep the steering change goes in the reboot's turn code | To read before step 3 is planned | No |
| What happened to the first-generation Python prototype and why keystone-go ended | The owner | No |
| Where Light Historian's code is | The owner | No |
| Whether the FCC's AI-call disclosure rules are final | To research before calls are built | No |

## Log

- December 18, 2026: the owner said Keystone will run on the Mac mini, beside the local model. The move is P22-17, early in step 1, before daily briefs with mail start. Code is still written on either machine.

- December 17, 2026, the plan: written as `docs/plan/SPEC-version-five.md`, step 1 in detail, and reviewed in `docs/reviews/version-five-plan-review.md`. Corrected here: Waymarks does have a download of its pages and files. What this run missed: the brief says a brief "reaches his phone" and nobody had checked that Keystone can send anything to a phone. It cannot yet; it is now in step 1.

- December 17, 2026, validity and portability: looked for a standard for memory and found none agreed, only early drafts. The owner said yes to facts that carry their own validity and to the two tests. The export format is recorded under Assumed. What this run missed: the brief named five kinds of memory and never asked how a fact stops being true.

- December 15, 2026, keys: the owner decided passkeys are set up in the app and that a person can bring their own key, choosing where and how it is kept. Six auth recommendations he did not answer are recorded under Assumed instead of being asked again. One question is left that changes the build: whether the lock is built inside this goal.

- December 15, 2026, auth and memory: the owner decided memory is a plug-in with Waymarks set up by a script, a key per person in the vault for memory, working while away only by explicit approval, and nothing personal as a constant in a committed file. He asked that no auth question be left for later; the ones still unanswered are listed above with a recommended answer each. What this run missed: the December 4 lock and the overnight watcher contradicted each other for eleven days as an assumption instead of a question.

- December 15, 2026, later still: the owner answered three questions. Short work branches are allowed; the old branches are cleaned up, with the seven unmerged ones kept as tags; this brief, the heart and the workflows moved into this repo with personal details left out. What this run missed: nobody had asked whether the repo's planning files should name the owner.

- December 15, 2026, later: the owner decided the assistant keeps the name Keystone for now, and decided the work is done on `main` with no other branches. The `v5` branch is dropped. Read the Keystone repo's rules before asking: `AGENTS.md`, `docs/plan/LOOP.md`, `PARALLEL.md`, `LANE-BRIEF.md` and `STATE.md` all tell agents to cut a branch per item from `reboot` in a work folder of its own, and no code names `reboot`. Three questions were open, and he answered them the same day. What this run missed: the merge into `main` on December 15 was done without asking what happens to `reboot` and the lane branches afterwards.

- December 14, 2026, later: the owner decided on one goal, the whole loop built to completion, with self-written skills, hooks and the full repair loop in. The sandbox came in with them. "Done" was regrouped by the loop's steps and the workflows were drawn in `docs/briefs/version-five-workflows.md`. For the harness, this brief's order replaces the order in section 11 of the owner's thesis.

- December 14, 2026: the owner decided that something outside the request that cannot be undone always asks. Checked the nine survey recommendations (`docs/briefs/version-five-heart.md` section 12) against this brief: only three were in it. Added the signal inbox, the undo list, the breakers, the cases and the steering choices to "Done", and put self-written skills, hooks and daytime interruptions out of scope. What this run missed: the survey's "now" items were written into the design but not carried into the brief the same day.

- December 13, 2026, later: the owner decided allowed-by-default with only money asking. Added the mandate, steering and the problems list to "Done", after a survey of eleven other harnesses (`docs/briefs/version-five-heart.md` sections 10 to 13).
- December 13, 2026: the owner decided it stays in Go and is a new branch from `reboot`. The first proof and what happens to the reboot's unfinished work went unanswered and are recorded as assumed. Clear check passed with those assumptions. What this run missed: the questions about budget, a date and which machine were asked late and are still open.
- December 12, 2026: started from the thesis, the heart and two days of conversation. Read the reboot's state file, rules and secret storage before asking. Five earlier recommendations went unanswered; they are recorded as assumed instead of asked again.
