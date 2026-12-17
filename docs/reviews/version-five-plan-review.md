# Plan review: version five, the loop

Verdict: ready with changes. The changes below were made to `docs/plan/SPEC-version-five.md` the same day.
Reviewed: December 17, 2026, by the agent that wrote the plan, against `docs/briefs/version-five.md` and the code. Nobody else has read it yet.

## The plan in three sentences

Keystone reads new mail and calendar changes for each person, sorts them with a local model that has no tools, and keeps what is open as goals and promises. Each morning it writes a short brief, sends a notice with no content to the phone, and learns from the taps. It is right when fourteen days of briefs have been read and the drills pass with two people and a tricked email.

## Holes

Most expensive first.

| # | Hole | Why it matters | Fix made | Before building? |
| --- | --- | --- | --- | --- |
| 1 | The narrow away key cannot open some tables of a database and not others: Keystone seals a whole database file under one key. | The plan said "tables nothing joins to" would be enough. It would not, and splitting them later means moving real data. | The new tables live in a second sealed file for each person, `watch.db`, from the start. It has the same key until the lock is built. | Yes |
| 2 | Facts found in mail would be kept nowhere. Mail is sensitive, and Keystone keeps sensitive facts only in a store's sensitive space, which the owner does not have. | Half of what the quick pass learns would vanish with no error. | They stay in the fact ledger, marked sensitive, and go to a store only once a sensitive space exists. | Yes |
| 3 | Nothing in the plan ever finds a goal. Mail holds promises; goals come from what the person says in chats. | The goals page would stay empty. | The memory pass, which already reads each exchange, returns goals and promises as well as facts. | Yes |
| 4 | Nothing stopped goals and promises taken from mail from reaching a hosted model through a chat. | Fixed rule 3 in spirit, and the brief's own rule. | Every row from a signal is marked sensitive. In step 1 State is put into no chat; "Ask about this" opens a held one. | Yes |
| 5 | The first useful thing came at the end of fifteen items, behind Gmail and the model. | Every earlier generation stopped before daily use. | The brief is built twice: first by code alone from the calendar and promises, which needs neither Gmail nor a model and can be used at once; then with mail and the model. | Yes |
| 6 | Two weeks of old mail would hold the one local model for hours while the person is trying to chat. | The first day would feel broken. | One message at a time, never while a person's own chat is using a local model, today's mail before old mail, and a limit on how much is read back. | Yes |
| 7 | The trial used only invented mail written by the same agent that writes the prompt. | A model can pass it and fail on real mail. | A second check: the owner marks fifty of his own sorted messages before mail is let into the brief. The marks stay in his own folder. | Before real briefs |
| 8 | The brief could be shown through the tunnel by default, which the brief document says sensitive screens should not be. | The tunnel's provider can read what passes. | Off by default, with a switch that says what it gives up. | Yes |
| 9 | Quiet asks were counted and not logged. They are not tool calls, but they do read a mailbox. | It sits too near fixed rule 4 to decide quietly. | One audit line an hour with the count, and a line for every ask that brought something or failed. | Yes |
| 10 | "A date in the line must be in the message" fails on "Friday". | Good promises would be refused, or wrong dates let in. | The model returns the words; code works out the date from when the message was sent and the person's time zone. | With P22-11 |
| 11 | The permission Keystone has cannot list a person's calendars. | "Only calendars the person owns" was a promise the code cannot keep by itself. | The main calendar, and any others named in a setting. | With P22-10 |
| 12 | The words given to the model were not settings. | They are what will be changed most. | `signals.sort_prompt` and `brief.prompt`. Changing one runs the cases. | With P22-11 |

## Proverbs

The project has no proverbs of its own, so these are the starter questions.

| Question | Answer | Note |
| --- | --- | --- |
| What varies? | Followed, after hole 12 | Times, limits, models and prompts are settings |
| Who decides? | Followed | Each person, for their own brief and what is turned down |
| Where is the off switch? | Followed | `signals.on` for a person, and the pause switch for everything |
| What happens on the next case? | Followed | A new source is a new reader that writes signals; nothing after the inbox changes |
| Do the pieces stand alone? | Followed, after hole 5 | Each item has its own proof |
| What does idle cost? | Followed | Two quiet requests every two minutes for each person, no model call, no money |

## Matters of taste

- Seven items is a guess. The first week will say.
- `today` notices could wait until the brief has earned trust. They are built last in step 1 for that reason.

## What this review did not check

- Any real email, or the local model's speed and quality. That is what P22-01 is for.
- Whether Calendar's sync token works under the one calendar permission Keystone holds. The documents read do not say. It is the first thing to try in P22-10.
- Push on the owner's own phone.
- Steps 2 to 6, beyond their order. Each gets its own review when it is detailed.
- An independent reader. The author reviewing their own plan misses what the author assumed.
