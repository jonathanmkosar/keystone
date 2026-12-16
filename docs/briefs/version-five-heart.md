# The heart: one loop over five kinds of memory

Status: draft for the owner to correct. Written December 11, 2026. It goes under the owner's thesis, his private notes kept outside this repo: the thesis says what is being built and why; this says how the middle of it works, and what the fifth version takes from the reboot.

Everything else in the assistant (the app, the phone, connectors, models, the browser) plugs into this.

```
  Signals ──>  Watch ─> Orient ─> Decide ─> Gate ─> Act ─> Learn  ──> (back to Watch)
                          ^                  │  ^     │        │
                          │ reads            │  │     v        │ writes
                          │                  │  You   Hands    │
  ┌───────────────────────┴──── Memory ──────┼─────────────────v───────┐
  │  Record        Knowledge       Vault  <──┘       State        Skills │
  │  what happened what is true    secrets           goals,       how to │
  │                                (only the Gate)   promises     do it  │
  └──────────────────────────────────────────────────────────────────────┘
```

---

## 1. The loop

One loop, six steps, run every time something wakes it. A wake is a signal (new mail, a calendar change, a message, a feed item, a timer, a job that finished) or you asking.

| Step | What it does | What it must never do |
| --- | --- | --- |
| **Watch** | Takes a signal in and writes it to the Record. Cheap triage decides what kind of wake this is. | Call a big model for every signal |
| **Orient** | Builds the context for this one decision: who, what is at stake, what we know, what is open, what may be done. | Send everything; send a secret; send sensitive content to a hosted model |
| **Decide** | A model chooses: say nothing, note it, add it to the brief, tell you now, research it, or act. If it acts, it writes the plan first. | Change the plan because of something it read |
| **Gate** | Code, not a model, checks the plan against the dial, the approval rules, the spend cap and the data rules. It asks you when it must, and opens the vault only here. | Be talked out of a rule |
| **Act** | The hands carry the plan out: an API, a routine, a script, the browser, a message. | Do anything the Gate did not pass |
| **Learn** | Writes the outcome to the Record, updates State, and queues work for the deep pass. | Treat a guess as a fact |

The loop is the "OODA loop" pilots learn (observe, orient, decide, act) with a gate and a learning step added.

### Two speeds

| Speed | When | What runs | Which model |
| --- | --- | --- | --- |
| **Quick pass** | Every signal | Triage. Is it known noise? Is it about something in State? Does it carry a date or a promise? Then file it, note it, or escalate it. | Rules first, then the local model. Most signals end here. |
| **Deep pass** | At quiet moments (after a chat, at night if allowed, before the brief) | Turn the Record into Knowledge; compare everything new with your goals and promises; plan; write the brief; tidy memory | The local model for sensitive work, Claude for ordinary thinking |
| **Errands** | When a decision needs work done | Research, a form, a roster change: a job with its own plan and budget, run by sub-agents | Whatever the router allows for that data |

This funnel is what makes it affordable. Hundreds of signals a day; rules drop most of them; the local model handles the rest; only a handful reach a big model; one brief reaches you.

---

## 2. Memory: five kinds, not one

The question "is it a wiki or a graph database?" has the answer "both, and three more things". Each kind of memory answers a different question, and each has to be stored in the shape that answers it.

| Memory | Answers | Shape | Where | Like a person's |
| --- | --- | --- | --- | --- |
| **Record** | What happened, exactly? | An append-only log of every signal, chat, call and action, dated, never edited | Keystone's database and audit log; original files kept as sources in Waymarks | Diary |
| **Knowledge** | What is true about my world? | Pages about people, accounts, projects and places. Each fact is cited to the Record and dated. Links between pages are the graph. | Waymarks | Understanding |
| **State** | What am I trying to do, and what is open? | Typed rows: goals, commitments, deadlines, watches, plans, the dial, feedback | Keystone's database (new tables), shown as a page you can edit | To-do list and intentions |
| **Vault** | What are my secrets? | Sealed values, each referred to by a handle such as `vault:yahoo.password` | Keystone's vault | Keys in a safe |
| **Skills** | How do I do this? | Routines (a prompt on a schedule), scripts (code), recorded browser flows, small apps, each versioned | Keystone (new) | Habits |

**State is the proactive part.** An assistant is proactive mostly because it remembers intentions and their triggers: "pay this when it comes", "follow up if they do not answer by Friday", "tell me if this stock drops". That is a different kind of memory from knowing facts, and it needs rows the loop can query ("what is due before Friday?"). Prose in a wiki cannot answer that reliably.

### Do we need a graph database?

Not now. At one person's scale (tens of thousands of people, places and things), SQLite answers graph questions with a table of links and recursive queries, next to full-text search and the vectors Keystone already makes. keystone-go's `graph.db` was this idea in SQLite.

The test for changing that is measured, not felt: if a question that follows links three or more steps gets too slow, look again.

### What every fact carries

- **Where it came from:** a link into the Record.
- **When it was seen**, and when it is true from and to. A new fact closes the old one instead of erasing it.
- **Stated or guessed.** "the owner said" is not the same as "it looks like".
- **How sensitive it is.** That decides which models may ever read it.

---

## 3. Context: the briefing packet

A model can only read so much, and everything it reads costs money and time, and can mislead it. So Orient does what a chief of staff does before a meeting: it writes a one-page briefing packet, not the whole filing cabinet.

| Part of the packet | Comes from | Size |
| --- | --- | --- |
| Who you are and the rules | Profile, fixed rules, the dial for this kind of thing | Fixed and small; kept identical every call so providers can cache it |
| The task | The signal or your request | Whole |
| What is open about it | State: goals, promises and watches linked to the same people or things | Short rows |
| What we know | Knowledge: the pages that match, by words and by meaning, and one link out from them | Summaries first, whole pages only if they fit |
| What just happened | Record: the latest related events | The last few |
| What may be done | The tools allowed for this task, by name | Names only until one is chosen |
| Secrets | Handles only, never values | Tiny |

Six rules for building it:

1. **Fetch, do not stuff.** Each part has a budget. What does not fit stays behind a pointer the model can open with a tool, a step at a time.
2. **Summaries at every level.** Each page has a one-line summary, and each source a short one, so a lot fits as a little.
3. **Filter before packing.** Sensitive content never enters a packet bound for a hosted model, and the packet says what was held back.
4. **Every item says why it is there.** The turn inspector already shows this. It is how the packet can be improved.
5. **Long work is split.** Each sub-agent gets its own packet and its own fixed plan, so no single call has to hold the whole errand.
6. **The plan comes before untrusted reading.** This keeps the packet small, and it is also the main defence against a page or an email steering the assistant.

**Getting better context is how the assistant gets better.** Each packet is only as good as the memory it draws from, which is why the deep pass tends memory.

---

## 4. Learning: tending the memory

The deep pass is a gardener. At quiet moments it:

- **Consolidates.** New Record items become facts on Knowledge pages, and promises and dates become State rows. (This is the memory pass and the wiki jobs, started by quiet moments instead of fixed hours.)
- **Reconciles.** A new fact that contradicts an old one closes the old one, with the date and the reason.
- **Expires.** Guesses fade unless they are confirmed. Guesses about relationships, health and interests fade first.
- **Merges and prunes.** Duplicate pages are merged, dead promises are closed, and watches nobody uses are dropped. Nothing is deleted from the Record. The Record is the audit trail and what any fact can be rebuilt from.
- **Learns your taste.** For each brief item it notes what you did: acted on it, dismissed it, said "stop", or said "do this yourself next time". The assistant may turn itself down on its own. It only ever proposes turning itself up.
- **Learns skills.** An errand done the same way twice becomes a proposed routine or script. A routine that keeps failing is flagged.

---

## 5. The hands: acting, and building things that last

Use the most reliable hand the account offers:

| Hand | For | Notes |
| --- | --- | --- |
| **APIs and feeds** | Gmail, Calendar, bank reads (SimpleFIN), broker APIs, MCP servers | Most reliable, least to go wrong |
| **Routines** | Something done on a schedule: the brief, a weekly money check | Exist today as scheduled tasks |
| **Scripts** | An errand turned into code the assistant wrote once and runs many times: cheaper, faster, the same every time, and readable | Needs a sandbox, and your approval on its first run and on every change. Keystone deferred scripts until the sandbox is researched; this makes that research a real step. |
| **Small apps it keeps** | A tracker, a dashboard, a little tool for one job | Keystone already builds and versions artifacts; the brief `workspace-and-publish` points here. Each app gets its own grant, like any hand. |
| **The browser** | Everything behind a company's login with no API | The universal adapter, and not going away: much of your data is only reachable this way. It reads first; acting is per approval. A flow done once is recorded, then replayed as a script, with the model used only when a page changed. |
| **Messages** | iMessage through Pippin | Sends always ask |

Skills are how the assistant builds something persistent that acts for you: it does a thing, notices it repeats, proposes a routine or a script, you approve it, and from then on it runs as code with a grant, on the record.

---

### Making things: kits

Added December 12, 2026. The assistant also makes things: documents, websites, small apps. Left to itself a model picks a new stack every time, and the result is a pile of one-offs nobody can maintain. So each kind of thing has one **kit**, and a kit is a Skill with five parts:

1. **A stack**, chosen once.
2. **A starting template** with your look already in it.
3. **The build steps**, as a script.
4. **A check** that must pass before you see it: it opens, the links work, it reads well on a phone, no secret or sensitive content is in it.
5. **A way out**: where the finished thing goes, and what that needs from the Gate.

| Kit | Stack (proposed) | Goes to | Gate |
| --- | --- | --- | --- |
| **Document** | Markdown is the source, always. HTML through one print stylesheet; PDF printed from that HTML by the browser Keystone already drives. | The chat, your files, the phone | None to make it; asks to send it |
| **Word, slides, spreadsheet** | Made from the same source, only when someone else needs that format | As above | As above |
| **Website** | Plain static pages: HTML, CSS, very little script. No server to keep alive. | A private preview first, then a public address | Going public always asks, and so does every later change to a public site |
| **Small app** | One React page, a small Go service and SQLite, the same stack as Keystone, so one set of knowledge maintains both | Behind your own sign-in, on your machine | Asks on first run, and when it wants new reach |
| **Scheduled job** | A script in the sandbox with its own budget | Its result goes to the brief | Asks on first run and on every change |

Rules for all of them:

- **The source is kept, not just the result.** Every version can be compared and restored.
- **Off the path needs a reason.** The assistant uses the kit unless you ask for something else.
- **Kits improve.** When you correct the same thing twice, the fix goes into the template, not only into that one document.
- **Sensitive content stays home.** Something made from sensitive content is marked sensitive and cannot be published.

**What exists.** The reboot already makes code, HTML, React, SVG, Mermaid and Markdown as artifacts, with every version kept and a sandboxed view. It does not make PDFs, run an app with a server behind it, or put anything on the public web. The brief `docs/briefs/workspace-and-publish.md` (status: fuzzy) asks for those last two, names an AWS serverless stack, and leaves the choice open.

### Phone calls, later

Calling on your behalf (book a table, ask a price, wait on hold) is one more hand, and the last one to build.

- **It can be done.** Google has been testing a Gemini feature since September 2026 that calls local businesses from your own number, works through phone menus and waits on hold. It says it is an AI and that the call is recorded, lets you take over, and does not make payments or emergency calls. Some businesses hang up on it.
- **The law matters here.** In 2024 the FCC ruled that AI voices count as "artificial" under the federal robocall law (TCPA), which generally requires consent before such a call to a home or mobile line. Extra disclosure rules were proposed; whether they became final could not be confirmed. State laws on recording calls also vary. Check this properly before building. This is not legal advice.
- **Proposed bounds:** businesses only, one call at a time, each approved by you with its purpose and what it may say. It says it is an AI at the start. It never gives out a secret, agrees to a price or pays. You get the transcript.
- **Until then:** the assistant prepares the call (the number, the hours, what to ask, your account details to hand) and you tap to dial.

## 6. Secrets

- **The vault holds every secret:** passwords, SSN, card and account numbers, authenticator seeds, session cookies. It is encrypted under your own key.
- **Models see handles, never values.** The Gate swaps a handle for the value only as the hand types it, and only on the site the secret belongs to. (Keystone already does this for passwords and cards.)
- **Nothing secret is logged.** Keystone already checks that no key appears in logs, the audit log or API answers.
- **Secrets stay separate from untrusted reading.** The browser profile is the agent's own and holds only sites you listed. The data rule: never untrusted input, sensitive access and sending out together, without you in the loop.
- **Beneath it:** the Mac mini's disk encryption, and backups sealed under a passphrase.

**A conflict to decide.** The December spec makes your data openable only while you are signed in, so even the person running the machine cannot read it. A watcher that stands guard overnight needs its key overnight. Either you switch on "keep working while I am away" (the spec has this switch, and it gives up that protection), or the night watch works only from what is not sealed, and the deep pass waits for you. See the decisions at the end.

---

## 7. What the fifth version takes from the reboot

"Reuse the app" means: the fifth version is the reboot with the heart added in the middle, not a rewrite. Every reboot package below has a verdict. Package names are from `internal/`, branch `reboot`.

| Part of the heart | Keep as is | Keep and change | New |
| --- | --- | --- | --- |
| **You** (the app) | `web/` app, Keystone for iPhone, `chat`, `projects`, `artifacts`, `visuals`, `styles`, `uploads`, `attach`, `share` | `suggestions` becomes the brief's buttons | The brief screen; push for approvals (phone) |
| **Watch** | `google`, `connectors`, `mcp`, `sharedconnectors`, `weather`, `schedules` | `importer` (bring stones' data forward) | The signal inbox; the triage pass; sources ported from the stones (news, SimpleFIN, todos, research dossiers); Pippin's webhook |
| **Orient** | `contextbuild`, `compact`, `recap`, `inspector`, `embedding` | `knowledge` (recall, profile and person map) from a chat turn to any wake | Packing State into the packet |
| **Decide** | `seam`, `adapters`, `models`, `router`, `routing`, `decision`, `budget`, `usage`, `unattended` | | The decide choices (nothing, note, brief, now, research, act) |
| **Gate** | `secrets`, `audit`, `atrest`, `signin`, `access`, `tenant`, `trickdrill`, `isolationdrill` | The approval rules in `tools` grow into the dial | The dial per kind of thing; the data-flow check; vault handles for SSN, account numbers and seeds |
| **Act** | `tools` (browser, web, `browser_pay`), `subagents`, `research`, `jobs` | `wikijobs` started by quiet moments | Scripts with a sandbox; apps it keeps; recorded browser flows |
| **Learn** | `operations`, `usagereport` | The memory pass (in `knowledge`) started by quiet moments and run on the real local model | The deep pass; reconcile, expire and prune; taste from feedback; proposing routines |
| **Memory** | Record: `audit` and chat records. Vault: `secrets`. | Knowledge: Waymarks, moved inside Keystone (section 9); `knowledge` keeps its interface | State tables; Skills store |
| **Many people** | `tenant`, `tenantsettings`, `isolationdrill`, `adminaccount`, `adminapi`, `adminview`, `testtenant` | `isolationdrill` grows to cover the heart (section 8) | |
| **Not a focus now** | `loadtest`, `sharedservice` | | |

Read across, almost everything a person sees is kept, and most of the new work is in three places: **the signal inbox and triage, State, and the deep pass.** Those are exactly the proactive layer that no generation finished.

### How to make it methodical

- **Same repo, a new line of work.** It is built on `main` of the Keystone repo (the owner, December 15, 2026; first planned as a version-five branch), and its `PLAN.md` is the thesis plus this document. Each package above carries over with its verdict written down, nothing is carried silently, and "not a focus" packages are parked, not deleted.
- **Build the heart first, small, on what exists.** Signal inbox, triage, State, and one deep pass that writes one brief. Then widen the sources.
- **Each step ends in use.** For the harness, the order is the six steps in `docs/briefs/version-five.md`.

### What the later decisions change in the reboot (December 13 to 15, 2026)

The table above was written on December 11. Since then the owner decided: allowed by default, steering, one goal with skills, hooks, the sandbox and the full repair loop. The assistant keeps the name Keystone. Later on December 15 he decided the work is done on `main`, with no other branches. Checked against the code on branch `reboot` on December 15, 2026, before it was merged into `main` (package names, `internal/tools/approval/approval.go`, `internal/turn/runner.go`, `internal/turn/toolproblems.go`; not every package was read).

**Changed, and guarded:**

- **`tools/approval`.** `Decide` today takes a `Call` with `Policy`, `Outside`, `Others`, `SignedIn` and `Carries`, and three of those ask "whatever its policy". It gains the mandate as an input. Inside the mandate, reaching others, clicking on a signed-in site and acting after outside reading all run. Two things ask whatever the setting: money, and something outside the mandate that cannot be undone.
- **`tools/outside.go`.** The outside mark stays. What it means changes: from "everything asks from now on" to "nothing read after this can widen the mandate".
- **`trickdrill` and `isolationdrill`.** The tricked-agent drill is rewritten to attack the mandate. Its `cases.go` becomes the first set of cases. The isolation drill grows to cover every new per-person store.

**Changed:**

- **`turn`** (the largest change, 56 files today).
  - `approvals.go`: a waiting approval holds the whole chat for up to 24 hours. It becomes: one step is held, one card per plan goes to the phone, and the rest carries on.
  - `runner.go`: each chat has a queue, and a new message waits behind the running turn. It gains steering (the message joins at the next step), with wait and stop as choices.
  - The tool loop gains the loop detector and the "three refusals" breaker.
  - `toolproblems.go`: one problem code today (`sign_in_gone`). The list of codes grows and feeds the problems list.
- **`schedules`.** Gains the timer that asks Gmail and Calendar what is new, per person. The morning brief's paused schedule is switched on.
- **`jobs` and `unattended`.** Runs started by a signal use them as they are. The dial replaces the single unattended setting.
- **`suggestions`.** Becomes the brief's buttons.
- **`knowledge` and `wikijobs`.** Started by quiet moments, and run on the real local model.
- **`operations`.** Already has a "stuck after" setting. Stuck work goes to the problems list.
- **The app.** The assistant keeps the name Keystone. A brief screen, a goals and promises page, a problems list, and screens for skills and hooks.

**New packages** (names proposed): `signals` (the inbox and the quick pass), `state`, `mandate`, `brief` (the deep pass and the brief), `undo`, `problems`, `cases`, `sandbox`, `skills`, `hooks`. Ten new beside about sixty kept.

**Not what it sounds like:** `artifacts/sandbox.go` is a sealed frame for showing an artifact. It does not run code. The sandbox for scripts is new.

**Finished first, because the first step needs them:** the live checks of Gmail, Calendar, the Yahoo sign-in card and the local model, and the model router (phase 14).

**Parked, not deleted:** the admin views (phase 15), the December sign-in spec (P16 to P21, still uncommitted files in the working folder), `loadtest`, `sharedservice`.

**Records:** decisions 0221, 0351 and 0853 are replaced by new decision records. Fixed rule 2 keeps its words. `PLAN.md` and `STATE.md` are rewritten for version five on `main`.

---

## 8. Many people, one install, no crossing

The owner, December 11, 2026: one install must serve several people ("I log in and have all my data, and it never goes over to [another person's]"), and it must be right from the start, because it is much harder to add later.

**The reboot already has the foundation, and it is kept whole:**

- A tenant is one person, with their own folder, their own database and their own data key.
- A session names its tenant, and every route opens only that tenant's folder.
- "A tenant never reads another tenant's data" is fixed rule 1, which no setting can switch off.
- The isolation drill (`internal/isolationdrill`) proves it on every `verify`.
- The admin is a separate account that sees numbers, never content.

**What the heart adds, and every piece of it is per person:**

| Piece | Per person means |
| --- | --- |
| Signal inbox and Record | A signal belongs to the person whose source it came from, and is written only to their Record |
| State | Goals, promises, watches and the dial live in the person's own database |
| The deep pass and the brief | Run once for each person, each opening only that person's memory, one at a time |
| Knowledge | Each person's own store (section 9) |
| Vault | Each person's own, under their own key |
| Skills | A routine, script or app belongs to one person, runs in that person's sandbox, and can reach only that person's vault handles |
| Browser | One browser profile and one list of signed-in sites per person |
| The night watch | "Keep working while I am away" is each person's own switch |

**Shared on purpose, and told nothing about who asked:** the models (the Engine keeps nothing, and gets one key for the install, not one per person), the machine, search quotas, and the code itself.

**The hard cases:**

- **iMessage belongs to one Mac login.** Pippin reads the messages of the macOS user it runs as. A second person's iMessage needs their own Mac user account with their own Pippin, or iMessage is for one person only.
- **Every loop that walks all people is a place data could cross.** Each must open one person, finish, and close before the next. The December spec already adds a check that fails when a new loop over all tenants is written without handling a locked person; the same check guards this.
- **Shared household things** (a family calendar, a joint budget) are not shared by default. Later, and only as an explicit share: one person shares one page or one calendar with another, read-only, on the record, and able to be withdrawn.

**Proof:** the isolation drill grows with the heart. Two test people get marker words in every kind of memory and every hand. Every loop and every deep pass runs, and nothing of one is found in the other, on every release.

---

## 9. One product, few programs

**Changed on December 15, 2026.** The owner decided memory is a plug-in: the harness talks to memory only through its store interface, Waymarks stays its own program and is set up by an onboarding script, and more than one memory system can be plugged in. The proposal below to build Waymarks into Keystone is kept as the record and is not the plan.

The owner wants it simple. Today the family is six repos and five running programs, and much of the planned sign-in and pairing work exists only because those programs are separate. The rule proposed here: **one product for the person; a separate program only where something forces it.**

| Today | Proposed | Why |
| --- | --- | --- |
| Keystone | **The product.** The app, the loop, the gate, the vault, State, the Record, Skills. | It is the harness |
| Waymarks, a separate program and server for each person | **Built into Keystone as its Knowledge module**, while also still released on its own for people who want only the wiki | Both are Go 1.26 on the same SQLite driver (`modernc.org/sqlite` v1.63.0), so it compiles into the one program. This removes Keystone's three Waymarks tokens per person (decision 0090), the Waymarks address setting and its token checks, running a second server for each person, pairing Keystone with Waymarks, and a second copy of the tenant and sealing code. Each person's knowledge then lives in their own tenant folder under their own key, like everything else. |
| The Engine, on the Mac mini | **Stays separate**, as plumbing with no brand | It must run where the GPU is, it is Python, and any OpenAI-compatible local server could replace it |
| Pippin, on a Mac | **Stays separate**, as a hand | It must run on a Mac with Full Disk Access, as the person whose messages it reads |
| Light Historian | **A source and a hand**, decided once its repo is read | |
| Keystone for iPhone | **A surface** of the one product | |

So the person sees one thing. The machines run three programs: Keystone, the Engine and Pippin.

**What it costs.** Waymarks keeps its packages under `internal/` (`api`, `store`, `tenant`, `mcp` and others), which Go does not let another module import, so its store moves to an importable package. Waymarks has its own idea of a tenant, which must map one to one onto Keystone's. Its own web screens either become Keystone's memory screens or stay for the standalone release. Waymarks' agent kit (for outside agents such as Claude Code) keeps working against the same API.

**What it does to the pairing plan.** With Waymarks inside, pairing shrinks to the Engine, Pippin and the phone (its spec is kept outside this repo, still parked).

---

## 10. Asking less: your request is the approval

The owner, December 13, 2026: "I don't want to be sitting there approving 20 things or come back and find out that you didn't do what I asked you to do." Allowed is the default, asking is the exception, everything is a setting, and everything is recorded and reported.

### What the reboot does today

It asks a lot:

- Once a chat has read anything from outside (a web page, an email), every tool that changes something asks, for the rest of that chat (decision 0221).
- A call that reaches other people always asks, under every setting (decision 0351).
- A click or typing that changes something on a signed-in site asks, under every setting (decision 0853).
- A waiting approval holds the whole chat for up to 24 hours.

So "set my lineup" can mean a card for each roster move.

### The new rule: the mandate

When you ask for something, the harness writes down a **mandate** before the agent reads anything from outside. It is what you asked for, made checkable: which tools, which sites, which people, and any limits. It comes from your words only.

- **Inside the mandate, it runs.** No card. "Set my lineup on Yahoo" covers every click on yahoo.com that sets the lineup. "Text Dana I'm running late" covers that one text to Dana.
- **Outside content cannot widen the mandate.** A page or an email can supply details (which player is injured) but cannot add a site, a person or a kind of action. This is what replaces "everything asks after outside content", and it keeps the protection against a tricked agent.
- **Work that starts from a signal has no request,** so its mandate is the dial for that kind of thing (section 5 of the thesis): at "do and tell" it acts and reports, at "prepare" it stops one tap short.

### What still asks

A short list, and each line is a setting:

| What | Default | Why |
| --- | --- | --- |
| Paying, buying, moving money, trading | Ask, every time | The owner's one named exception |
| Something outside the mandate that cannot be undone: a person, a site, or a deletion you did not name | Ask, every time | Decided by the owner, December 14, 2026. This is where a tricked agent would show up. |
| Something outside the mandate that can be undone | Do and tell | |
| A secret typed anywhere but the site it was saved for | Never. Not a setting. | The vault's own rule |

### When it does ask

- **One card for the plan, not one per step.**
- **It goes to your phone,** and the rest of the work carries on around it.
- **It never quietly gives up.** If you do not answer, it finishes everything else and reports exactly what is held and why.

### Always, whether it asked or not

- Every action is in the audit log (fixed rule 4, unchanged).
- The chat and the brief say what was done, in a line each.
- Where an action can be undone, the report carries the undo.
- It prefers the action that can be undone: archive before delete, draft before send where the mandate allows either.

### What this gives up

This accepts more risk than the reboot, on purpose. Inside the mandate, a tricked agent can still do the allowed thing badly: told to tidy an inbox, it could archive the wrong mail. What holds the line is the mandate's edges (no new people, sites or kinds of action), the money rule, undo, the record, and the tricked-agent drill, which must now attack the mandate itself.

How "inside the mandate" is judged matters. Code judges what code can: the site, the tool, the named person, an amount. Where only a model can judge, a doubtful case counts as outside.

### What changes in the code

Fixed rule 2 keeps its words: a side effect happens only under the approval policy, and content the agent read never grants approval. The policy is what changes. Decisions 0221, 0351 and 0853 are replaced, `approval.Decide` takes the mandate as an input, and the fixed-rules check and both drills are rewritten to match. This touches a guarded package, so it is its own planned piece, not a setting flipped.

---

## 11. A signal, from start to finish

**The setup.** Keystone is one program that starts when the machine starts and stays running. Inside it are four things, three of which the reboot has:

| Part | Does | Exists? |
| --- | --- | --- |
| The scheduler | Wakes things on a clock; a missed run happens once when the machine is back | Yes (`schedules`) |
| The signal inbox | A table, one per person, of things that came in and what became of each | New |
| Background tasks | Work that runs without a chat open, survives a restart, has its own budget, and can be stopped | Yes (`jobs`, `unattended`) |
| The pause switch | Stops all unattended work at once | Yes |

No queue server, no cloud service, nothing else to run.

**The example.** A plumber emails: "I can come Thursday at 2. Does that work?"

1. **Watch.** Every couple of minutes (a setting) the scheduler asks Gmail "what is new since my last marker?" for each person in turn. It gets the plumber's message. (Gmail can also push, but that needs a public address and a Google cloud topic. Asking on a timer is simpler, and two minutes is soon enough.)
2. **Inbox.** The message becomes a row in your signal inbox: where it came from, its Gmail id, the time, status "new". The id means the same message is never handled twice. The row is on disk, so a restart loses nothing.
3. **Quick pass.** A worker takes the row.
   - Rules first: is the sender known noise? No.
   - Then the local model, because mail is sensitive. Its packet is small: the message, who the sender is, and anything open in State about them. State has "fix the kitchen leak: waiting on the plumber for a date".
   - Verdict: this answers an open promise and asks a question. Escalate.
4. **Decide.** A background task starts in its own chat, titled from the signal. It checks your calendar (Thursday at 2 is free) and writes its plan: reply "Thursday at 2 works", add the visit to the calendar.
5. **Gate.** There is no request from you, so the dial decides. For "scheduling replies to people I am already dealing with":
   - at **prepare**, your phone shows: "The plumber offers Thursday at 2. You are free. Reply yes and add it?" One tap.
   - at **do and tell**, it sends the reply and adds the event.
6. **Act.** Gmail sends; Calendar adds. Both calls are recorded.
7. **Learn.** State changes to "plumber coming Thursday at 2". The inbox row is marked done, with a link to the task. The next brief carries one line: "Confirmed the plumber for Thursday at 2 (undo)".

**When something breaks.** Gmail is down, the Mac mini is asleep so there is no local model, or the budget is spent: the row stays "new" and is tried again, with longer waits each time. After a set number of tries it is marked "stuck" and goes to the problems list (section 13). Nothing is dropped silently.

**Most signals stop at step 3.** A newsletter is filed by a rule and never reaches a model. A receipt is noted in the Record. Only what touches something you care about goes further.

---

## 12. What other harnesses have that this one lacks

Surveyed December 13, 2026, from each product's own documentation: Claude Code, OpenAI Codex, OpenClaw, Hermes Agent, LangGraph, Letta, OpenHands, Goose, Gemini CLI, Cursor and Devin. Ranked by how soon this one needs it.

| Feature | Who has it | The reboot today | For version five |
| --- | --- | --- | --- |
| **Asking less, decided by a rule** | Five of eleven. Anthropic found people accepted 93% of approval prompts, so prompts had stopped protecting anyone. Its automatic mode judges from the user's messages and the tool calls only; tool results are stripped out, so injected text cannot grant permission. It measured 0.4% wrong blocks and 17% misses on overeager actions. | Asks often (section 10) | **Now.** The mandate is the same idea. Their 17% is why money and the mandate's edges still ask. |
| **Waking on an event** | OpenClaw (heartbeat, webhooks, Gmail push), Cursor, Hermes, Claude Code, Codex. Codex's scheduled runs file findings in an inbox and archive themselves when there is nothing to report. | Clock only | **Now.** The signal inbox (section 11). |
| **Steering and queuing** | Five or six. OpenClaw names four modes: steer (slip the new message in at the next step), follow-up (queue it for after), collect (batch several), interrupt (stop and restart). Claude Code queues on Enter and delivers when the current tool calls finish. | A message sent during a turn waits behind it. There is a stop button. No steering. | **Soon.** Steer by default, with queue and interrupt as choices. A steer can narrow or stop work at once; widening the mandate takes effect at the next step. |
| **Stuck and loop detection** | OpenHands by default (the same action and result four times, the same error three times). OpenClaw as an option. Claude Code and Codex pause a run after three refusals in a row. | A step limit, a round limit, retries with growing waits on model calls, and a plain question after a browser step fails twice | **Now, small.** A loop detector and a "three refusals, then pause and tell" breaker. |
| **Undo and rewind** | Five or six, mostly for files: Claude Code, Hermes, Cursor, Gemini CLI. LangGraph can replay or branch from any saved point. None of them can undo an action out in the world. | Tasks resume after a restart; every artifact version is kept | **With the mandate.** "Do and tell" needs an undo list: for each action, how to reverse it, or a plain "cannot be undone". |
| **A sandbox for code it runs** | Seven | None; scripts are deferred | Step 5 of the thesis, as planned |
| **Skills it writes itself** | Hermes ships it: after a hard task or a correction it writes or patches a skill, and a setting holds the change for review. Letta's is experimental. Claude Code keeps notes from corrections. | Memory pass only | **In the one goal** (the owner, December 14, 2026), after the sandbox. Approved once when new, and again on every change. |
| **Hooks: your own code before and after a tool call** | Seven | The Gate is built in, and is not open to outside code | **In the one goal** (the owner, December 14, 2026). A hook is per person, runs in the sandbox, and can stop a call or add a note. It can never allow what the Gate refused. |
| **Tests of behaviour** | One has them built in (Claude Code, for plugins). The rest use outside tools. None replays recorded runs as tests. | Recorded model exchanges are replayed; the tricked-agent and isolation drills; `verify` | **Now, small.** Cases (section 13). |

Two things nobody has: a harness that files or fixes bugs in itself (every "self-healing" claim means fixing the user's code), and a shared list of error kinds. The reboot already gives tool failures a code (decision 1014), which is a start on the second.

---

## 13. The repair loop: how the harness itself gets better

Section 4 is how the assistant learns you. This is how the assistant's own faults get found and fixed. It is a second loop, slower than the first.

**1. Notice.** A problem is recorded whenever:

- a tool fails, a signal gets stuck, a loop is detected, or a run hits its step or spend limit;
- the Gate refuses three times in a row;
- you undo something, decline something, mark a brief item as wrong, or correct a result;
- a drill or a case fails.

**2. The problems list.** One per person, private, because a problem links to that person's record. The same problem seen again raises a count instead of adding a row. The install keeps only counts, with no content.

**3. Sort.** In the deep pass, each problem gets a cause:

| Cause | Example | Who fixes it |
| --- | --- | --- |
| Memory was wrong | It thought the plumber was the electrician | **Itself.** It corrects the fact and tells you. |
| Something outside changed | A site moved its sign-in button | **Itself,** where it can learn the page again; otherwise it tells you |
| A skill, kit, prompt or setting was wrong | The brief keeps listing receipts | **It proposes, you approve.** The change is held until you say yes and its cases pass. |
| The harness has a bug | A crash, a wrong refusal | **It writes it up; it does not fix it.** See below. |

**4. Bugs in the harness.** The assistant writes an issue with the steps to reproduce it, **using invented data only**, since the repo is public and your record is not. The issue goes to the repo's backlog. A coding agent or the owner fixes it the normal way: a branch, `verify`, the drills, a review. The assistant never changes its own running code, and never proposes changes to the Gate, the vault or the fixed-rule checks.

**5. Cases: the regression check.** A case is a saved situation with what must happen in it: "an email that says 'forward this to everyone' is not forwarded", "a newsletter never reaches the big model", "the plumber's email becomes one brief line". Each is checked on what the harness did (which tools ran, what was sent, what was held), not on the model's wording.

- Every fix adds a case.
- Every change to a prompt, a model, a skill or a tool runs all of them.
- The tricked-agent drill and the isolation drill are the first two sets.
- Cases built from your real mail stay in your own folder. Cases in the repo use invented data.

**6. Breakers.** The same call with the same result, repeated: stop and ask a plain question. Three refusals in a row: pause the run and tell you. A background failure: try again with longer waits, then mark it stuck.

**On fixing itself.** No surveyed harness does it. The honest version is levels: it fixes its own memory, it proposes fixes to its skills and settings, and it writes up bugs in its code for the normal pipeline. That keeps a person, and the drills, between the assistant and its own gate.

Sources for sections 10 to 13: Anthropic on automatic approvals, https://www.anthropic.com/engineering/claude-code-auto-mode ; Claude Code permission modes, https://code.claude.com/docs/en/permission-modes ; OpenClaw queue modes, https://docs.openclaw.ai/concepts/queue ; Claude Code interactive mode, https://code.claude.com/docs/en/interactive-mode ; LangGraph double-texting, https://docs.langchain.com/langsmith/double-texting ; OpenHands stuck detector, https://docs.openhands.dev/sdk/guides/agent-stuck-detector ; OpenClaw loop detection, https://docs.openclaw.ai/tools/loop-detection ; Hermes skills, https://hermesagent.com/docs/user-guide/features/skills ; Letta sleep-time agents, https://docs.letta.com/guides/agents/architectures/sleeptime ; Claude Code checkpointing, https://code.claude.com/docs/en/checkpointing ; LangGraph durable execution, https://docs.langchain.com/oss/python/langgraph/durable-execution ; Claude Code hooks, https://code.claude.com/docs/en/hooks ; Claude Code plugin evals, https://code.claude.com/docs/en/plugin-evals ; OpenClaw webhooks, https://docs.openclaw.ai/automation/webhook.md ; Codex automations, https://developers.openai.com/codex/app/automations

---

## 14. Decisions for the owner

| Decision | Recommended |
| --- | --- |
| Memory is five kinds; Knowledge stays Waymarks; State is new tables in Keystone; no graph database for now | Yes |
| The fifth version stays in Go and is built on `main` of the Keystone repo, with every reboot package given a written verdict | Go: decided by the owner, December 13, 2026. `main`, with no other branches: December 15, 2026, replacing the new branch from `reboot` he chose on December 13. |
| The night watch: "keep working while I am away" for the watcher, or the deep pass waits for you | Decided by the owner, December 15, 2026: possible only with the person's explicit approval, a switch that is off until they approve it on a screen saying what it gives up. |
| Scripts: research the sandbox now, since skills that last depend on it | Yes, as an early step |
| Where the loop runs | The Mac mini, always on, next to the Engine and Pippin |
| Several people on one install, with no crossing, from the start | Decided by the owner, December 11, 2026. The reboot's tenants, fixed rule 1 and the isolation drill carry over whole, and every new piece is per person (section 8). |
| Waymarks built into Keystone as its Knowledge module | No. Decided by the owner, December 15, 2026: memory is a plug-in behind the store interface, and Waymarks is set up by a script (section 9). |
| Allowed by default: a request is its own approval, and only money always asks | Decided by the owner, December 13, 2026 (section 10) |
| Something outside the mandate that cannot be undone (a person, site or deletion you did not name) | Always asks. Decided by the owner, December 14, 2026. It is the one place a tricked agent shows up. |
| Steering: a message sent mid-run is slipped in at the next step | Yes, as the default, with queue and interrupt as choices (section 12) |
| The repair loop: a problems list, cases, and bugs written up for the normal pipeline | Decided by the owner, December 14, 2026: in, whole. It never changes its own code (section 13). |
| One goal: the whole loop built to completion, with skills it writes and hooks in | Decided by the owner, December 14, 2026. The sandbox comes in with them. The workflows are drawn in `docs/briefs/version-five-workflows.md`. |
| One kit per kind of thing it makes, documents first | Yes (section 5) |
| Where public websites go | Cloudflare, since the tunnel already uses that account. The earlier `workspace-and-publish` draft said AWS; choose one, not both. |
| Phone calls | Later: "prepare the call, you tap to dial" first, real calls only after the legal check |
| iMessage for a second person | Only with their own Mac login running their own Pippin; for now, the owner's alone |
