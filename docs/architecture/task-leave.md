# Leave for a task

One answer from the person lets the agent carry out a task without asking at each step. Built in P10-23. Decision [1043](decisions/1043-one-answer-covers-a-task-and-only-the-persons-own-answer-gives-it.md) says what was weighed; it amends decision [0220](decisions/0220-the-rule-decides-each-call-and-an-approval-covers-one-call.md).

## Why

The owner asked on December 19, 2026 for an agent that "is not bothering me and just does what I say". Two rows of [approvals.md](approvals.md) made most of the cards: a tool that changes something asks every time once the chat has read anything from outside, and a click or typing on a site the person is signed in to asks every time. An errand such as "sign in to my search service, get my key and save it" was a card at every step.

## What the person sees

The agent calls `allow_task` before the steps that would each ask. The call shows one card:

> For “Get my search key”, let the agent work without asking each time, for 30 minutes in this chat: click and type on harbour.example, signed in as you; and use save_search_key. On a site, paying, buying, sending, posting, deleting and typing personal data still ask each time, and so does anything that reaches other people.

Under it: "Asking because this is your one answer for the whole task. Nothing can answer it for you." **Approve** gives the leave. **Not now** gives none, and each step asks as before.

## What a leave covers

For `agents.task_leave_lasts` (30 minutes as shipped) from the answer, in that chat only:

| Call | Under a leave |
| --- | --- |
| A click or typing on a site the card named, or a name under it, signed in | Runs without asking |
| A tool the card named, after outside content or under `ask` | Runs without asking |
| A click whose words pay, buy, send, post or delete (`agents.browser_ask_words`) | Asks |
| Typing personal data, or sending a form that holds it | Asks |
| An element that could not be read | Asks |
| `browser_pay` | Asks |
| Anything that reaches other people | Asks |
| A tool set to `never` | Refused |
| A site or a tool the card did not name | Decided as with no leave |
| `allow_task` itself | Asks, always |
| A person who switched Browse freely off | Every click and typing asks: nothing is judged for them, so nothing is known to be plain |

A call that runs under a leave is recorded in `tool_approvals` as `standing`, as a call under `always` is. It is never recorded as the person's own answer to that call, and the approval it runs with does not pass `approval.CheckReach`.

## How it is built

- **The rule** is in `internal/tools/approval`, the guard of fixed rule 2, which imports nothing of Keystone's. `Leave` has no exported field, and only `GaveLeave(answer, tools, sites)` makes one that covers anything, from an `Answer` that approved a call of `allow_task`. `Call` gained `Leave`, `Site` and `Grave`. `Decide` reads them after `never` and after reaching other people, and before everything else.
- **The tool** is `internal/tools/leave`. `Read` checks a call: a task of at most 200 characters, at most five sites and five tools, each site read by `guard.CheckSite` (a main domain, never an address of numbers or a whole country's ending), each tool a name that is not one of the browser's and not `allow_task`. `Run` only says what was allowed. It changes nothing.
- **The turn** (`internal/turn/leave.go`): `leaveFor` reads the chat's `allow_task` rows in `tool_approvals` whose status is `approved` and whose `decided_by` is the person, written only by an approval route when the person answers; every answer still fresh counts, each for its own time (since P10-29; until then the newest alone). An answer older than the setting, or from the future, or whose input no longer reads, is no leave. `grave` marks `browser_pay`, and any click or typing the browser's guard did not judge as browsing or as plain work on a signed-in site. `approveStep` forces `allow_task` to `ask`, and the policy route refuses `always` for it.
- **No new table.** The leave is the approval's own row, so it is in the audit log and the chat's record like every answer, and deleting the chat deletes it.
- **What the agent is told:** `agents.act_for_me_text` gained one sentence: when a task needs several steps that each ask, call `allow_task` first.

## One answer on a card

Built in P10-29, decision [1048](decisions/1048-one-answer-on-a-signed-in-sites-card-covers-the-site-for-the-task.md). `allow_task` needs the model to ask. A person's own model may not, and then an errand on a signed-in site is a card a step.

- **The card for a plain click or typing on a signed-in site carries `leave_site`.** `offerLeave` sets it when the card is asked: the reason is the signed-in site, the call is not grave, and a leave lasts at all.
- **`POST /api/v1/chats/{id}/turns/{turn}/approvals/{approval}/approve-task`** approves the call and writes the leave (`giveLeave`): an approved `allow_task` row for that one site, decided by the person, in the card's turn, with a call id no call has. A card without `leave_site` is refused with 409 `not_for_task`.
- **Nothing else changed.** `leaveFor` reads the row as any leave, and `approval.Decide` is as it was. A click that pays, buys, sends, posts or deletes, typing of personal data and a call that reaches other people ask as before, with a card that has two answers.
- **On the screen** the card gains "For this task" between Approve and Not now, and a line: "For this task: this runs, and plain steps on harbour.example run without asking for a while in this chat. Paying, buying, sending, posting and deleting still ask." (`web/app/src/approvalWords.ts`). The leave's own row shows as an answered card: "Allowed. The steps it names run without asking for a while."

## Fixed rule 2

"A side effect outside Keystone happens only under the approval policy, and content the agent read never grants approval." It holds as written:

- A leave is the person's own answer to a card Keystone drew. A page can tell the agent to ask for one. It cannot give one, widen one, or answer the card.
- The card names every site and tool the leave covers. Nothing is added to a leave after the answer.
- What a bad page most wants (a payment, a message to other people, a deletion, the person's own data typed into a form) is outside every leave.

## Settings

| Key | As shipped | What it does |
| --- | --- | --- |
| `agents.task_leave_lasts` | `30m` | How long an answer stands. From 1m to 24h. Read at start. |

## Checked by

- `go test ./internal/tools/approval` (`leave_test.go`): only an approved answer to the leave card gives a leave; it covers what it named and names under a named site, never a name that only ends alike; under it a named call runs with an approval for that call alone that is not the person's answer; reaching others, a grave call, `never`, and the card itself are decided as with no leave.
- `go test ./internal/tools/leave`: what `Read` takes and refuses; the card's words; the tool runs only with an approval.
- `go test ./internal/turn` (`leave_test.go`, the real HTTP server and the fake provider): the person allows the card, the chat then reads a notice board that tells the agent to send a postcard, and the named tool runs with no card while the postcard still asks; the leave stands in the next turn; it lapses; another chat has none; declined, everything asks; `always` is refused for `allow_task`.
- `verify`, the standing check `approval` (`tools/verify/leave.go`): the same edges on the rule itself, and what `allow_task` refuses to read.

## Provisional

- On the owner's try with his own model and a real site. Whether a local model calls `allow_task` unprompted is not proven by any test here: the tests script the model.
- The card is the plain approval card. It has no list layout of its own.

## Not here yet

- A leave cannot be taken back before it lapses, short of deleting the chat. A Stop on the card would be the place.
- Sites he trusts the agent on always, with no task (part 2 of the item), are held until this has been lived with.
- The iOS app shows the card as any approval card; nothing there was changed.
