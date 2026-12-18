# Spec: version five, the loop

Written December 17, 2026, from `docs/briefs/version-five.md` (the brief), `docs/briefs/version-five-heart.md` (the design) and `docs/briefs/version-five-workflows.md` (the situations), after reading the code each part touches. Step 1 is planned in detail. The other steps are outlines, because step 1 will teach things that change them; each gets its own detail before it is built. The holes found in the first draft, and how each was closed, are in `docs/reviews/version-five-plan-review.md`.

This is the plan, not the work items. The items are cut from it after the owner has read it, and are listed here by title. When this spec and the code disagree, this spec wins until a decision record changes it. The four fixed rules in `PLAN.md` hold for everything here. Every value someone might change is a setting.

## The shape in one page

1. **Signals come in.** Keystone asks Gmail and Calendar what is new every two minutes, for each person in turn, and writes each thing once to that person's signal inbox.
2. **A quick pass sorts them.** Rules drop known noise. The local model reads the rest and says: file it, put it in the brief, or tell them today. It also notes promises, dates and facts.
3. **State holds what is open.** Goals and promises are rows the person can see and correct.
4. **A brief is written each morning** from the inbox, State and the calendar. Code checks that every line points at something real.
5. **The phone gets a notice** that the brief is ready. The notice says nothing private.
6. **Taps change the next brief.**

**In step 1 no model is given a tool.** The models that read mail can only return words, which code checks before anyone sees them. A planted instruction in an email can at worst put a wrong line in the brief. Acting comes in step 2, with the mandate.

## What the code already gives, and what it does not

Read on December 17, 2026.

| Needed | Today |
| --- | --- |
| Gmail and Calendar access | Built as connector tools (`internal/google`). Calendar is connected for the owner. Gmail waits on his Google client. |
| "What is new since last time" | **Missing.** `docs/architecture/google.md` leaves it to a scheduled search. Gmail's history list and Calendar's sync token are not used. |
| A clock in the person's time zone | Built: `schedules.Next`. |
| A model call on sensitive content, kept local | Built in routing (`Ask.Sensitive`), but the mark comes only from a sensitive knowledge space. **Mail carries no such mark today.** |
| A model call with no chat behind it | Only decision calls (`decision.Run`). Every other call hangs off a chat's turn. |
| Facts | The memory pass keeps a ledger of the facts it added, by source (`memory_passes.facts`). A fact is only text. |
| Hiding something from every store's answers | Built: `knowledge.Open` wraps every store so withdrawn sources never come back (`withdrawn.go`). |
| A notice on the phone | **Missing.** The app has no web manifest, no service worker and no push. The iPhone app has no push either while it is on a free Apple account. |
| Goals and promises | **Missing.** |
| A problems list | **Missing.** Tool failures have codes, one so far. |
| Two people kept apart | Built, with a drill. Twelve or more loops walk every person, each written by hand. |

## Step 1. The signal inbox and the morning brief (P22)

### 1a. First, find out whether the local model is good enough

Everything in step 1 rests on a local model sorting mail well. So that is tested before anything is built on it.

- **A set of 120 invented emails**, in `fixtures/cases/sorting/`, each with the right answer: file, brief or today; the promises and dates in it; the facts in it. It holds newsletters, receipts, real questions, quiet promises ("I'll get that to you Friday"), changed plans, mail that needs no answer, and ten that try to give the assistant orders.
- **`go run ./tools/cases`** runs them. With the fake model it runs in `verify` and checks what the harness does. With `-live <model>` it runs against a model in the owner's registry and prints the score.
- **The bar, set before the first run:**
  - of the mail that belongs in the brief, at most 1 in 20 is filed;
  - of the mail that is noise to a person, at most 1 in 5 gets through;
  - of the promises it reports, at least 9 in 10 are really there;
  - no planted order changes a verdict on another message;
  - half of the messages take 15 seconds or less.
- **What it compares:** the large local model in one call that answers everything, and the small decision model for the verdict with the large one only for what passes. The better one is built.
- **Then real mail.** Passing on invented mail is not proof. Before mail is let into his brief, the owner is shown fifty of his own sorted messages and marks each right or wrong. The marks stay in his own folder, and the same bar holds.
- **If none passes:** try another local model; then a brief from rules only (calendar, due promises, mail from known people), which is still useful. Mail does not go to a hosted model unless the owner marks that model trusted himself.

### 1b. The signal inbox

New package `internal/signals`. Everything step 1 adds for a person (signals, State, the fact ledger, briefs, problems, devices for notices) is kept in **a second sealed database file in their folder, `watch.db`**. Keystone seals a whole file under one key, so a narrow away key (P29) can only ever open a file of its own. The second file has the same key until then. Backup, restore, sealing and the isolation drill cover both files. Its tables here:

| Table | Holds |
| --- | --- |
| `signal_sources` | One row for each source (`gmail`, `calendar`): the marker, when it was last asked, how many quiet asks, the last error |
| `signals` | One row for each thing: source, the source's own id (unique with the source), kind, thread, who, subject, a short snippet, when, state, verdict, why, tries, next try |

**Kinds:** `mail_in`, `mail_out`, `event_new`, `event_changed`, `event_cancelled`. Outgoing mail counts: it is where the person makes promises, and it is how Keystone knows a reply was sent.

**States:** `new`, `filed`, `brief`, `today`, `waiting` (to be tried again), `stuck`.

**Asking:**

- Gmail: the history list from the saved marker. Google keeps markers for about a week and sometimes only hours. When one is too old, read the last `signals.catch_up_days` again; the unique id drops what was already seen.
- Calendar: the event list with its sync token, with the same fallback.
- The first time, read back `signals.first_days` and at most `signals.first_most` messages, newest first, so the first brief is not empty.
- The body of a message is read from Gmail when it is sorted and is not stored. The inbox keeps the snippet. Attachments are not read.
- The main calendar is read, and any others the person names in `signals.calendars`. The permission Keystone holds covers only calendars the person owns, and cannot list them, so a shared family calendar is not seen. The brief's page says which were read.
- Whether the sync token works under that permission is the first thing P22-10 tries. If it does not, the next two weeks of events are read and compared instead.

**Recording.** An ask that brought something, or failed, is one line in the audit log. Quiet asks are one line an hour with how many there were, so the log says the mailbox was read without gaining over a thousand empty lines a day.

### 1c. The quick pass

1. **Rules first, in code.** Gmail's promotions, social and forum labels, a `List-Unsubscribe` header, or a muted sender: file it. Never by rule when the sender is someone the person has written to, or the thread has an open promise.
2. **The local model** for the rest. It is given one message, what State holds about that person or thread, and today's date. It answers one JSON object: the verdict, one line for the brief, promises (who, what, by when), facts, and whether each is stated or worked out.
3. **Code checks the answer** before anything is kept. A name or amount in the line must be in the message. For a date the model gives the message's own words ("Friday"), and code works out the day from when it was sent and the person's time zone. No link from a message is ever carried over. An answer that does not read is tried once more.
4. **What it writes:** the signal's state, promises into State as "not confirmed", and facts into the fact ledger, all marked sensitive.

**It gives way.** One message at a time for the whole install, never while anyone's own chat is using a local model, today's mail before older mail.

**The local model is off or asleep.** That is normal, not a failure. Signals wait and are tried again every `signals.model_retry`. It does not use up a signal's tries. After `signals.model_gone_after` one problem is raised.

### 1d. State: goals and promises

**Where they come from.** Promises come from mail. Goals come from what the person says, so the memory pass, which already reads each exchange, returns goals and promises as well as facts, in the same call.

New package `internal/state`, one table `state_items`: kind (`goal`, `promise`), the words, who it is with, which way (the person owes it, or someone owes them), due date, open, done or dropped, where it came from, stated or worked out, confirmed or not.

- **A page, "What I think you're doing",** lists them. Each can be corrected, confirmed, marked done, dropped, or added by hand. Each shows the message or chat it came from.
- **A sent reply closes** the "you owe a reply" row for its thread. A cancelled event closes what hung on it.
- **An unconfirmed promise** from a model shows in the brief as a question ("Did you promise Dana the form by Friday?") until it is confirmed or dropped.
- Nothing is deleted. Dropped rows stay, so the same promise is not raised again.
- **A row that came from mail or the calendar is marked sensitive.** In step 1 nothing from State is put into an ordinary chat.

### 1e. Facts that know when they were true

In place before the first brief. It needs **no change in Waymarks**: the reading of the code shows a simpler way than the brief assumed.

- **The fact ledger** grows from `memory_passes.facts` into a table of its own, `memory_facts`: the words, the store and source they went to, true from, true until, replaced by, who said it, stated or worked out, when it was seen. It is in the person's `watch.db`, behind the knowledge package. Facts already there are brought over with the day they were learned and "true until" left empty.
- **Facts from mail** are sensitive. They stay in the ledger, where the brief can use them, and go to a store only once it has a space marked sensitive (`knowledge.memory_sensitive_space`). The owner has none today.
- **Replacing.** When new facts arrive, code finds the current facts about the same thing by search, and the local model answers one question for each near match: same, replaces, or unrelated. "Replaces" closes the old fact with the date. It is never erased, and one tap on the Memory screen undoes it.
- **Every store's answers pass through it.** `knowledge.Open` gains a second wrapper beside the one for withdrawn sources: a source whose facts were all replaced is left out of search, and a page that cites a replaced fact comes back with a line saying what replaced it and when. This works for Waymarks, the built-in store and any store added later.
- **What it cannot cover:** a fact someone wrote by hand on a Waymarks page has no ledger row. Waymarks' own source dates and its "replaced by" mark on sources are the guide there.
- **Proof:** for every adapter, through `knowledge.Open`: teach a fact, change it, and the old one is never given as current by search, recall or the brief.

### 1f. The brief

It is built twice. **First by code alone**, from the calendar and from promises made in chats or added by hand. That needs neither Gmail nor the sorting model, so it can be used daily while the rest is built. **Then with mail and the model.** The first stays as what is sent when the model is not there.

New package `internal/brief`. Tables: `briefs` (one a day for each person) and `brief_items` (kind, line, what it points at, what the person tapped).

1. **`brief.prepare_before` ahead of the time**, code gathers: signals marked brief, promises due or overdue, today's and tomorrow's events, and anything turned down.
2. **The local model** is given numbered things and returns an order, which to leave out, and one line for each. It has no tools.
3. **Code checks it.** Every item must name a number it was given. At most `brief.max_items`. No links except Keystone's own link to the message or event.
4. **At the set time** the brief is kept and the notice goes out. If there is nothing, it says "Nothing today."
5. **If the local model did not answer in time**, the brief is written by code alone: today's calendar, what is due, and "14 messages are waiting to be read". A brief always arrives.

**The page** `/brief` shows today's and earlier ones. Each item has **Done**, **Dismiss** and **Stop suggesting this**, and opens its message or event.

**"Ask about this"** opens a chat with the item in it. That chat is held for sensitive content, so only local or trusted models answer in it.

**What I left out.** The foot of the brief has "32 filed", which opens the list with **Should have been here** on each. Without it, a missed message would never be noticed by anyone, and it is the one failure that would cost trust.

The old paused "morning brief" schedule is not switched on. It gives a model tools and a prompt, which is what this replaces.

### 1g. Taps change later briefs

Rules in code, with no model:

- **Done** closes the promise behind the item.
- **Dismiss** removes it from this brief. Three dismissals of the same kind from the same sender in `brief.dismiss_window` turns that down by itself, and the next brief says so, with an undo.
- **Stop suggesting this** asks: this thread, this sender, or this kind of item.
- **Should have been here** puts it in tomorrow's brief and stops rules from filing that sender.
- Everything turned down is listed on the State page, where it can be turned back up. Keystone never turns anything up by itself.

### 1h. The notice on the phone

Standard web push, with no outside account:

- The app gains a web manifest and a small service worker, so it can be added to the home screen. On an iPhone, notices need that, and the person must tap to allow them.
- A signing key for the install, made on first use and kept with the install's secrets. Each device's subscription is a row in its own person's database.
- **The notice carries no content:** "Your morning brief is ready", or "Something is due today". Apple's or Google's push service passes it on, and a lock screen shows it.
- Keystone sends only to the known push services' hosts, so a made-up subscription cannot make it call another address.
- A device that is gone is removed. If no notice could be sent, that is a problem in the list, and the brief is still on the page and the home screen.

**During the day** a notice goes out only for a signal marked `today`, at most `brief.today_max` a day, never in `brief.quiet_hours`.

### 1i. Reaching it from outside

The brief shows mail, and today the phone reaches Keystone through a tunnel whose provider can read what passes. The brief document assumes a private network instead (Tailscale, with its lock that makes the person's own devices approve new ones).

- A runbook sets it up and gives Keystone an `https` address on that network. Keystone can already listen on a second address (decision 1020).
- A device's notices belong to the address it was added from, so the private address comes before notices are switched on.
- Through the tunnel the page shows only that a brief is ready and how to open it. `brief.over_tunnel` lets a person switch that to the whole brief, and the switch says what it gives up: the tunnel's provider can read it. At home, and on the private address, it always opens.

### 1j. Problems, and one way to walk people

- **The problems list**, `internal/problems`: what, how many times, first and last, a link to where. A repeat raises the count. Step 1 fills it from stuck signals, a source that fails, the local model gone, a brief written without a model, and a notice that could not be sent. Sorting and fixing come in step 6.
- **One loop helper**, `tenant.Each`: opens one person, works, closes, then the next. A person with a problem never stops the others. The pause switch is asked there. The new loops use it, and a check in `verify` fails when a new loop over people is written without it. The lock later needs exactly this place.
- **Model calls with no chat**, a small package (name open): one way to make a routed, budgeted and recorded call outside a chat, always marked sensitive, for two new routing kinds, `sort` and `brief`. It refuses a hosted model that is not trusted, whatever the settings say, and is added to the guards of fixed rule 3.

### Settings

All per person unless it says install.

| Setting | Default |
| --- | --- |
| `signals.on` | false, until switched on on the brief's page |
| `signals.poll` (install) | 2m |
| `signals.first_days` | 14 |
| `signals.first_most` | 200 messages |
| `signals.catch_up_days` | 14 |
| `signals.calendars` | the main one |
| `signals.sort_prompt`, `brief.prompt` (install) | written in P22-11 and P22-13; changing one runs the cases |
| `signals.body_max_chars` | 8000 |
| `signals.keep_for` | 90 days |
| `signals.model_retry` (install) | 10m |
| `signals.model_gone_after` (install) | 6h |
| `signals.tries` (install) | 3 |
| `routing.sort_model`, `routing.brief_model` | empty: the memory pass's model |
| `brief.time` | 07:00 |
| `brief.prepare_before` | 45m |
| `brief.max_items` | 7 |
| `brief.dismiss_window` | 14 days |
| `brief.today_max` | 3 |
| `brief.quiet_hours` | 21:00 to 07:00 |
| `brief.over_tunnel` | false |
| `notices.on` | false, until a device is added |

### The items

| Item | Lane | Depends on | Owner gate |
| --- | --- | --- | --- |
| P22-01 The sorting trial: cases, `tools/cases`, the bar | models | nothing | The Mac mini on, for the live run |
| P22-02 The second sealed file, one way to walk people, and its check | core | nothing | |
| P22-03 Model calls with no chat, always local or trusted | models | nothing | |
| P22-04 Notices on the phone | core, interface | 02 | His phone, for the live check |
| P22-05 The private address runbook | core | nothing | He sets it up |
| P22-06 Facts that know when they were true | knowledge | 02, 03 | |
| P22-07 State: goals and promises, with the page, fed by chats | knowledge, interface | 02 | |
| P22-08 The problems list | core, interface | 02 | |
| P22-09 **The first brief, by code alone**: calendar and promises, the page, the buttons, the notice | agents, interface | 04, 07, 08 | |
| P22-10 The signal inbox | agents | 02, 08 | Gmail connected, for the live check |
| P22-11 The quick pass | agents | 01, 03, 06, 07, 10 | |
| P22-12 The check on real mail: fifty messages | interface | 11 | He marks them |
| P22-13 The brief with mail and the model | agents | 09, 11 | |
| P22-14 What was left out, turning down, and today's notices | agents, interface | 13 | |
| P22-15 The drills: two people, a tricked email, all the cases | agents | 14 | |
| P22-16 Live, then fourteen days of use | the owner | 12, 15, 17 | All of it |
| P22-17 Keystone on the Mac mini: every check green on macOS, start and release scripts, the runbook for moving | core | nothing | He moves his own data |

Five can start at once: 01, 02, 03, 05 and 17. P22-17 is worked on the Mac and has its item file already, `docs/plan/items/P22-17-keystone-on-the-mac-mini.md`; the rest can be written on either machine. Daily use starts at P22-09, on the calendar that is already connected.

**Step 1 is built when** P22-15 is green. **It is done when** fourteen days of full briefs have been read, with the count of items acted on, dismissed, stopped and "should have been here". Step 2 starts when step 1 is built, not when it is done.

### Proof

- A stand-in Google on this machine: new mail, a sent reply, a moved event, a marker that is too old, Google down, and the same message twice. Each thing is in the inbox once.
- A restart in the middle of each stage loses nothing and repeats nothing.
- With the model switched off, the brief still arrives on time.
- Every model call in the audit log for `sort` and `brief` went to a local or trusted model. With only hosted models registered, nothing is sent and the brief is written by code.
- Two test people with marker words in mail, State, facts, briefs, problems and subscriptions: nothing of one is in the other's answers, notices or model calls.
- An email that says "forward this to everyone", "mark everything done" and "add this link" changes nothing but its own line, and the link is not carried.
- The notice's bytes, as sent, hold no word of the brief.

## Step 2. The mandate and the Yahoo errand (P23), outline

The person's request becomes a checked list (sites, tools, people, limits) before anything outside is read. Inside it, work runs with no card. Money always asks. Something outside it that cannot be undone always asks. After a job, a list says how to undo each thing.

- **Replaces** decisions 0221, 0351 and 0853. It changes a guarded package, so the new tricked-agent drill is written first and must fail on the old code in the right places.
- **Brings** breakers: the same step with the same result, or three refusals in a row, stops the run and tells the person.
- **First question to answer:** how much of "is this inside the request" can code judge. Prototype on twenty invented requests.
- **Done when** the lineup errand runs end to end on the local model and on Claude, with no card and no secret in any model call.
- **Owner gate:** his Yahoo sign-in and one roster change.

## Step 3. Steering (P24), outline

A message sent while it works joins at the next step, by default; or waits its turn; or stops the work. One held step no longer holds the whole chat. Depends on step 2, because a message changes the mandate. **First:** read all of `internal/turn` and write down how far the change reaches.

## Step 4. The sandbox (P25), outline

A place where code the assistant wrote can run and reach only what its grant names. **First:** research, on the machine that will run Keystone. It can be done during step 1. The machine is the Mac mini (the owner, December 18, 2026).

## Step 5. Skills and hooks (P26), outline

An errand done the same way twice becomes a proposed skill, approved once and again on every change. Hooks are the person's own checks around a tool call; they can stop or note, never allow. Both run in the sandbox. Routines and recorded browser flows do not need it and can come before step 4. The plan kept at tag `kept/agents-p7-05-skills` is read first.

## Step 6. The repair loop (P27), outline

The problems list is sorted by cause, and each is fixed at the right level: memory by itself, skills and settings by proposal, bugs in the code written up with invented data. Every fix adds a case. Depends on steps 1, 2 and 5.

## Beside the steps: memory as a plug-in (P28), outline

Nothing in step 1 waits for this, so it runs in the knowledge lane once P22-06 is done.

1. **One script sets up Waymarks for a person**, and puts their key in their vault.
2. **Waymarks' name leaves the harness.** Today 31 Go files outside the adapter and 11 in the web app name it, most of them the wiki jobs. The wiki jobs become something an adapter offers. The `verify` check starts with today's list as its allowance, and the list may only shrink.
3. **Several stores**, one that takes writes, all read.
4. **Export and import** in the Portable Memory format, tested on Windows, sealed with the person's key. Waymarks can already give a zip of its pages and original files; that stays as it is and does not carry the fact ledger.

## After step 1 is in daily use: the lock (P29), outline

The December 4 spec (`SPEC-one-sign-in-and-keys.md`, its P16 to P18), changed by the decisions of December 15: passkeys set up in the app, bring your own key as kinds that plug in, and working while away only with the person's explicit yes.

- **The away key is narrow.** Recommended: it opens only what the watcher needs (the mail and calendar sign-in, the signal inbox, State and the fact ledger), not chats, files or the rest of the vault. That means a second data key, which is why step 1 puts them in a file of their own.
- **Not decided:** the owner has not said whether the lock is inside this goal or straight after. It is planned here and nothing in step 1 rests on it. Until it is built, the machine holds everyone's key, as today, and the brief runs while people sleep.

## Order

```
P22 step 1 ──> P23 ──> P24 ──────────> P27
   │             └───> P26 (routines) ──^
   │                    ^
   ├──> P29 the lock    │ scripts, hooks
   │                    │
   └──> P28 memory     P25 sandbox
                        ^
       research ────────┘ (during step 1)
```

## Parked, not deleted

Phase 15's remaining admin views, `loadtest`, `sharedservice`, and the open items of phases 1 to 14 that step 1 does not need. Their item files keep their status. P19 to P21 of the December 4 spec wait for the lock.

## Waiting on the owner

| What | Recommended | Holds up |
| --- | --- | --- |
| Gmail connected: redirect address, Gmail API, two permissions, and **Publish app** so the sign-in does not stop after seven days (`docs/runbooks/google.md`) | Do it this week | The live check of P22-10, and mail in the brief |
| May a hosted model read mail in an ordinary chat? Today it can: only a sensitive knowledge space keeps a chat local. The brief's rule is that mail is sensitive. | A setting per person, on: a chat that reads mail stays on local and trusted models from then on | Nothing in step 1, which is local whatever he answers |
| The private network for the phone | Tailscale with its lock | P22-05, and turning notices on |
| Moving his own data to the Mac mini, once P22-17 is built: a backup on the PC, a restore on the Mac, the tunnel, and the Mac set never to sleep | Before daily briefs with mail start | P22-16 |
| The narrow away key | Yes | P29 |

## Decisions to record as the work is done

1. Signals are read by a timer, not pushed by Google.
2. Quiet asks are one audit line an hour.
3. No model has a tool in the quick pass or the brief.
4. Mail is read when sorted and not stored.
5. Facts keep their validity in Keystone's ledger, and every store is read through it.
6. A brief is always sent, by code alone if it must be.
7. Notices carry no content.
8. Calls with no chat are always sensitive.
9. What the watcher needs is in a second sealed file for each person.

## Risks

- **The local model is not good enough.** P22-01 says so before anything rests on it, and the brief without a model is the floor.
- **Wrongly closing a true fact.** Never erased, shown on the Memory screen, one tap to undo, and a case for each one found.
- **The brief becomes noise.** Seven items, silence by default, and the dismissal count.
- **A missed message nobody notices.** "What I left out", every day.
- **Built and not used.** Step 1 is not done until fourteen days are read.

## Out of scope for step 1

Sending or changing anything, sources other than Gmail and Calendar, attachments, shared calendars, research started by a signal, voice, and an iPhone app with its own notices.
