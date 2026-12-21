# Leave for a task

One answer from the person lets the agent carry out a task without asking at each step. Built in P10-23. Decision [1043](decisions/1043-one-answer-covers-a-task-and-only-the-persons-own-answer-gives-it.md) says what was weighed; it amends decision [0220](decisions/0220-the-rule-decides-each-call-and-an-approval-covers-one-call.md).

## Why

The owner asked on December 19, 2026 for an agent that "is not bothering me and just does what I say". One row of [approvals.md](approvals.md) made most of the cards: a tool that changes something asks every time once the chat has read anything from outside. An errand of several such steps was a card at every step.

## What the person sees

The agent calls `allow_task` before the steps that would each ask. The call shows one card:

> For “Get my search key”, let the agent work without asking each time, for 30 minutes in this chat: use save_search_key. Anything that reaches other people still asks each time.

Under it: "Asking because this is your one answer for the whole task. Nothing can answer it for you." **Approve** gives the leave. **Not now** gives none, and each step asks as before.

## What a leave covers

For `agents.task_leave_lasts` (30 minutes as shipped) from the answer, in that chat only:

| Call | Under a leave |
| --- | --- |
| A tool the card named, after outside content or under `ask` | Runs without asking |
| Anything that reaches other people | Asks |
| A tool set to `never` | Refused |
| A tool the card did not name | Decided as with no leave |
| `allow_task` itself | Asks, always |

A call that runs under a leave is recorded in `tool_approvals` as `standing`, as a call under `always` is. It is never recorded as the person's own answer to that call, and the approval it runs with does not pass `approval.CheckReach`.

## Skip the review (called "For this task" until decision 1083), on any card

Built in P10-30, decision [1050](decisions/1050-a-card-can-be-answered-for-the-task-and-covers-the-calls-connector.md). The model does not always ask first, and a person with a connector that clicks and types then met a card at every step.

A card for a call may carry a third answer, **Skip the review** (decision [1083](decisions/1083-a-connectors-tools-are-set-together-and-the-tasks-answer-is-called-skip-the-review.md); it was called "For this task"), with one sentence under the buttons that says what it covers:

> Skip the review: every tool of Browser runs without asking in this chat for the next 30 minutes, whatever it does. Anything that reaches other people still asks.

Answered so, the call runs and the person's answer is a leave:

| The call's tool | The leave covers |
| --- | --- |
| A connector's | Every tool that connector last listed |
| The server's own | That tool alone |

No card offers it for a call that reaches other people, for `allow_task`, for `get_location`, or for an address the agent wrote itself after outside content. With `agents.task_leave_lasts` unreadable, no card offers it.

How it is built:

- When a call asks, `offerLeave` (`internal/turn/leave.go`) writes the tools and the sentence on the card's row, in `leave_tools` and `leave_words`. The tools come from `Connectors.Family`, which reads Keystone's record of the connector. The card's `task_leave` is the sentence.
- `POST .../approvals/{approval}/approve-task` approves the call as `approve` does, then `giveLeave` writes a second row: an approved `allow_task` answer, decided by the person, for those tools. Its call id starts `task:`, which no tool call's does. A card with no `task_leave` answers 409 `not_for_task`.
- `leaveFor` reads that row with every other. A row the turn wrote is read with `leave.Given`, which holds it to no count of tools; the model's own asking keeps its five.
- The rule in `internal/tools/approval` is unchanged.

## Always, on the same cards

Since P10-31 (decision [1051](decisions/1051-an-always-tool-runs-after-outside-content-when-keystones-review-clears-the-step.md)) a card that may carry `task_leave` also carries `always`, and the web card then shows **Always** in the place of **For this task**: one remembered answer is enough on a card. Answered so, the tools the card named are set to `always` for the person in every chat, with no end, and after outside content Keystone's review of each step is the net. A card whose tools are all `always` already carries only `task_leave`, and shows **Skip the review**.

Nothing of the leave changed: `task_leave`, `approve-task`, `giveLeave` and `leaveFor` are as they were, and a client that knows only those, as the iPhone app does, works as before. A call covered by a leave is not sent to the review; the leave is the person's own answer. [step-review.md](step-review.md) has the rest.

## How it is built

- **The rule** is in `internal/tools/approval`, the guard of fixed rule 2, which imports nothing of Keystone's. `Leave` has no exported field, and only `GaveLeave(answer, tools)` makes one that covers anything, from an `Answer` that approved a call of `allow_task`. `Call` gained `Leave`. `Decide` reads it after `never` and after reaching other people, and before everything else.
- **The tool** is `internal/tools/leave`. `Read` checks a call: a `task` of at most 200 characters and, in `tools`, at least one and at most five names of tools that change something, none of them `allow_task`. `Run` only says what was allowed. It changes nothing.
- **The turn** (`internal/turn/leave.go`): `leaveFor` reads the chat's `allow_task` rows in `tool_approvals` whose status is `approved` and whose `decided_by` is the person, written only by an approval route when the person answers; every answer still fresh counts, each for its own time. An answer older than the setting, or from the future, or whose input no longer reads, is no leave. `approveStep` forces `allow_task` to `ask`, and the policy route refuses `always` for it.
- **No new table.** The leave is the approval's own row, so it is in the audit log and the chat's record like every answer, and deleting the chat deletes it.
- **What the agent is told:** `agents.act_for_me_text` gained one sentence: when a task needs several steps that each ask, call `allow_task` first.

## Fixed rule 2

"A side effect outside Keystone happens only under the approval policy, and content the agent read never grants approval." It holds as written:

- A leave is the person's own answer to a card Keystone drew. A page can tell the agent to ask for one. It cannot give one, widen one, or answer the card.
- The card names every tool the leave covers. Nothing is added to a leave after the answer.
- A message to other people, which is what a bad page most wants, is outside every leave.

## Settings

| Key | As shipped | What it does |
| --- | --- | --- |
| `agents.task_leave_lasts` | `30m` | How long an answer stands. From 1m to 24h. Read at start. |

## Checked by

- `go test ./internal/tools/approval` (`leave_test.go`): only an approved answer to the leave card gives a leave; it covers the tools it named and no other; under it a named call runs with an approval for that call alone that is not the person's answer; reaching others, `never`, and the card itself are decided as with no leave.
- `go test ./internal/tools/leave`: what `Read` takes and refuses; the card's words; the tool runs only with an approval.
- `go test ./internal/turn` (`leave_test.go`, the real HTTP server and the fake provider): the person allows the card, the chat then reads a notice board that tells the agent to send a postcard, and the named tool runs with no card while the postcard still asks; the leave stands in the next turn; it lapses; another chat has none; declined, everything asks; `always` is refused for `allow_task`.
- `go test ./internal/turn` (`taskleave_test.go`): a connector's first card offers "For this task" and says what it covers; answered so, the connector's other changing tool runs with no card, in that turn and the next; another tool still asks and offers a leave for itself alone; a call that reaches someone and the leave card offer none, and the route refuses them; another chat has none.
- `verify`, the standing check `approval` (`tools/verify/leave.go`): the same edges on the rule itself, and what `allow_task` refuses to read.

## Provisional

- On the owner's try with his own model. Whether a local model calls `allow_task` unprompted is not proven by any test here: the tests script the model.
- The card is the plain approval card. It has no list layout of its own.

## Not here yet

- A leave cannot be taken back before it lapses, short of deleting the chat. A Stop on the card would be the place.
- The iOS app shows every card with two answers; "For this task" is in the web app only.
