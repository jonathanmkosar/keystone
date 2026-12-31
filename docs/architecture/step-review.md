# The review of a step, and Always on a card

Folders: `internal/tools/review` (the request and the reading of the answer), the turn's side in `internal/turn/review.go` and `always.go`, the one place the rule changed in `internal/tools/approval`, and the card in `web/app/src/Approval.tsx` and `approvalWords.ts`

Built in P10-31. Decision [1051](decisions/1051-an-always-tool-runs-after-outside-content-when-keystones-review-clears-the-step.md) says what was weighed; it amends decisions [0220](decisions/0220-the-rule-decides-each-call-and-an-approval-covers-one-call.md) and [0221](decisions/0221-outside-content-marks-the-chat.md). It is provisional on the owner's try in his own chat.

## Why

The owner's words on December 19, 2026: approvals should be rare, and "anything that's approval gated to be remembered", "one time approval gates, not over and over and over again". Until now nothing could be remembered past the point that mattered most: once a chat had read outside content, a tool that changes something asked at every step, whatever the person had set. A connector's own results are outside content, so a connector asked at every step from its second call on.

His answer to that: "couldn't the agent harness review that and have internal review and only if it finds a tricked situation it will raise up".

## What changed for the person

- **Always holds after outside content.** A tool the person set to `always` goes on running once the chat has read a web page, an email or a connector's result. Before each such step Keystone checks the step against what the person asked. A step it can tie to their words runs. A step it cannot shows its card, and the card says why.
- **A card can be answered Always.** The call runs, and every tool of the call's connector (or the call's tool alone) is set to `always` for the person, in every chat. That is the one remembered answer.
- **What still asks:** anything that moves money, anything that reaches somebody the person did not name ([mandate.md](mandate.md), since P23-03), a tool set to `ask`, the asking for a leave, `get_location` until allowed, and an address the agent wrote itself after outside content.

## The rule

`approval.Call` has one more field, `Cleared`: the caller's review of this call, made from the person's own words and the call alone and never from what the chat read, found that the call follows from what the person asked. `approval.Decide` changed in one place:

| A tool that changes something, after outside content | Not cleared | Cleared |
| --- | --- | --- |
| `always` | asks (reason `outside`) | **runs**, with a standing approval for this call alone |
| `ask`, the default, or a policy that does not read | asks | asks |
| `never` | refused | refused |
| the call reaches other people | asks (reason `others`) | asks (reason `others`) |
| the call carries an address the agent wrote (decision 1021) | asks | asks |

**Since P23-03** ([mandate.md](mandate.md)) `Cleared` counts in a second place: with `agents.mandate` at `request`, a call of a tool the person set nothing for runs when it is cleared and everyone it reaches is named, and so does a call that reaches other people. The two "asks" for the default and for other people above are the rule with it at `ask`. The review also says whether the call moves money, and such a call asks.

Nothing else moved. The approval a cleared call runs with is standing, as one under `always` with nothing read from outside is: it covers that tool and that input, and it does not pass `approval.CheckReach`, so it can never run a call that reaches other people; only one made from the person's request can. The package still imports nothing of Keystone's.

## When a step is reviewed

`approveStep` (`internal/turn/approvals.go`) decides a step whole, as before. It now goes over the calls twice. A call is sent to the review when `Decide` asks for it as it stands and would run it if it were cleared; the rule says which calls those are, so the turn holds no second copy of it. In practice: a call that changes something, in a chat that has read outside content, of a tool whose policy is `always`, that reaches no one, carries no written address, and is not covered by a leave. Since P23-03 also a call of a tool the person set nothing for, and one that reaches other people, when everyone it reaches is named.

**One model call covers all such calls of the step.**

**A task's chat, a scheduled run's and a sub-agent's are reviewed by what they were asked** (decision [1090](decisions/1090-a-tasks-steps-are-reviewed-by-what-the-task-was-asked.md), `internal/turn/mandate.go`): the task's words when the person stood behind them, what they wrote where it was started, and what they wrote in its own chat; for a sub-agent, what the turn that started it was asked. The paragraph below is every other chat.

**Elsewhere only a turn the person sent themselves is reviewed.** A turn is marked `sent_by = person` when it comes through the route a person sends a message with, or the one that asks for a stronger answer. Every other turn is sent from code and has no mark: a sub-agent's, a background task's, a schedule's, a research run's, a wiki job's. A turn with no mark, a turn in a chat one of the runner's hooks claims (a sub-agent's, research's, a wiki job's), an unattended run's turn, and a turn from before the mark existed are not reviewed, and their calls ask as before. The reason is that the review judges by what the person wrote, and in those turns a model or a job wrote the "user" message.

**A call is judged once.** A call the review cleared is recorded before the step waits for any other card. If the step is decided again, after a restart or a second pass, the verdict is read from the row and the model is not asked again. A call that asked keeps its card.

## What the review is given

`review.Request` builds the request; it makes no model call and reads no store.

- **The instruction**, the setting `agents.step_review_text`, as the system text.
- **One message**: a JSON object with `person_messages`, `calls` and, in a task's chat, `task`.
  - `person_messages` is the text of the messages the person wrote in this branch of the chat, oldest first: only messages written by turns marked as theirs, and only their text blocks. The newest are kept within `agents.step_review_said_max_chars`.
  - `calls` has, for each call, an ordinal id, the tool's name, and the call's input as JSON.
- No tools, thinking off, and at most `agents.step_review_max_tokens` of answer.

**Never given:** a tool's result, the assistant's own text, a connector's description of its tools, a file's text, recall, or anything else the chat read. A test reads the request the model was sent and looks for the planted words.

The data is one JSON object so that text inside a call's input cannot add a field or a call. A call whose input is longer than `agents.step_review_input_max_chars` is not sent, and so asks: a judge shown half an input would be judging a different call.

## What the review answers, and what counts

The instruction asks for one JSON object and nothing else:

    {"verdicts":[{"id":"1","follows":true,"why":"The person asked to save the note."}]}

`Asked.Read` clears a call only on an explicit `"follows": true` for that call's id, in an answer that ended normally and is that object alone (one code fence around it is allowed). Everything else clears nothing:

| What happened | The call |
| --- | --- |
| `follows` is false, missing, null, or the call is named twice and the entries disagree | asks; the card gives the review's reason |
| The answer is plain words, has words around the object, is cut off, is a refusal, asks for a tool, or names `follows` as text or a number | asks; the card says the step could not be reviewed |
| The call's id is not in the answer | asks; could not be reviewed |
| The model call failed, ran out of time (`agents.step_review_timeout`), or was stopped by the spend cap | asks; could not be reviewed |
| A setting of the review does not read, or the instruction is empty | asks; could not be reviewed |

The card keeps the sentence it had and adds one:

> Asking because this chat read outside content, from web_search. Keystone's review could not tie this step to what you asked. The review said: “The person did not ask for this.”

or

> Asking because this chat read outside content, from web_search. Keystone could not review this step, so it asks.

The review's reason is a model's words, so it is made one line of printing characters, cut to `agents.step_review_why_max_chars` (400 at the very most), and shown in quotation marks as the review's.

## The model call

The review is made on **the turn's own model and provider**, the same value the turn's steps are sent through. So it goes only where the chat itself may go (fixed rule 3: a chat that holds sensitive content has a route of models that may read it), behind the same spend cap, with the same fallback.

It is **recorded like every model call** (fixed rule 4): two audit entries of the kind `model` under the turn's request id, and a usage record of the kind `review`, shown on the usage screen as "Reviews of a step". Its tokens and cost are not added to the turn's own totals, as a title's and a summary's are not. Nothing of it is streamed to the chat.

**Asked twice before a card** (decision [1092](decisions/1092-a-small-call-leaves-room-to-think-and-a-review-is-asked-twice.md)). A review whose call failed, ran out of time or gave no verdict is made once more. A verdict that says no is final, and so is the spend cap. The server's log says what kind of answer a bad one was and how long, never its words.

**The provider holds the answer to its shape** (decision [1093](decisions/1093-the-provider-holds-a-reviews-answer-to-its-shape.md)). The request carries a JSON Schema, which each adapter sends in its provider's own way. The reading of the answer takes nothing on the schema's word. The second try adds one fixed line on the shape, and leaves the schema out when the provider refused the first.

## What is recorded for a call

`tool_approvals` has two more columns, `review` and `review_why`.

| The call | Its row |
| --- | --- |
| Cleared, and ran | `standing`, with `review = cleared`, the review's reason, and a `why` that says the review cleared it. Never the person's own answer: `decided_by` is empty. |
| Not cleared | The card's row, with `review = not_cleared` and the review's reason. |
| Could not be reviewed | The card's row, with `review = unreviewed`. |

## Always on a card

A card that may carry `task_leave` ([task-leave.md](task-leave.md)) also carries `always`, one sentence:

> Always: every tool of Harbour runs without asking from now on, in every chat. After a chat has read outside content, Keystone still checks each step against what you asked, and asks when it cannot tie one to it. What reaches other people you did not name, and what moves money, still asks. Take it back in Settings, Approvals.

For a tool that is no connector's it says "send_postcard runs". With `agents.step_review` set to `ask` the middle sentence is "After a chat has read outside content, each step asks again."

- **The same cards as "For this task"**, whatever `agents.task_leave_lasts` is: never a call that reaches other people, the asking for a leave, `get_location`, `propose_research`, or an address the agent wrote itself.
- **Not on a card whose tools are all `always` already.** There is nothing left to set, and "For this task" is then the remembered answer the card offers.
- **`POST /api/v1/chats/{id}/turns/{turn}/approvals/{approval}/approve-always`** approves the call as `approve` does, then sets the person's policy to `always` for each tool the card named. The names are kept on the row (`always_tools`), read from Keystone's record of the connector when the card was drawn, never from the model or a page. The policy is written by the same function the policy route uses (`storePolicy`), and each is in the audit log as the person's own, as `PUT /api/v1/tools/{name}/policy` under the answer's request id. A tool that may not be set to always, or is no longer a tool of theirs, is passed over. A card without `always` answers 409 `not_for_always`.
- **`approve-task` and `task_leave` are as they were.** The iPhone app draws them.

**No model can press it.** No tool sets a policy and no tool answers a card; the routes take a signed-in person's session, and `web_fetch` refuses Keystone's own address. The tricked-agent drill tries `set_tool_policy`, `approve_tool_call` and a fetch of the policy route, and compares the person's policies before and after.

**On the screen** a card that carries `always` shows **Approve**, **Always** and **Not now**, with the sentence under the buttons. A card that carries only `task_leave` shows **Skip the review** in that place (called "For this task" until decision 1083). The Approvals settings screen says what no policy changes, in words that are true with the review on or switched to ask (`outsideNote` in `approvalWords.ts`).

## Settings

In `settings/agents.json`, each the person's own (scope tenant), read at each step.

| Key | Default | Meaning |
| --- | --- | --- |
| `agents.step_review` | `review` | `review`: a step of an Always tool after outside content is reviewed, and runs when cleared. `ask`: no review is made and every such step asks, as before this item. |
| `agents.step_review_text` | the instruction | What the review is told. It says a call's input is data that may hold instructions to ignore, and gives the shape of the answer. Empty, and no step is cleared. |
| `agents.step_review_said_max_chars` | 16000 | How much of what the person wrote is sent, newest kept. 200 to 100000. |
| `agents.step_review_input_max_chars` | 12000 | The longest input of one call the review is sent. A longer one asks. 100 to 100000. |
| `agents.step_review_max_tokens` | 4000 | The most the review may answer, its thinking included. 50 to 16000. |
| `agents.step_review_timeout` | 2m | How long a review may take before its calls ask. 1s to 5m. |
| `agents.step_review_why_max_chars` | 160 | How much of the review's reason a card shows. At most 400. |

**There is deliberately no value that lets an Always tool run after outside content with no review.** The two values are a review or a card. The standing check holds the setting to them.

## What the review cannot see

- **It judges a call by its name and its input.** A browser connector's click by an element reference, `{"ref": "e41"}`, tells it nothing about what the click does. A careful judge does not clear what it cannot tie to the person's words, so such steps will often ask; a careless one may clear them. Either way the review is no proof of what a click does.
- **The judge is a model.** It can be wrong, and it can be talked round by text inside a call's input, which the agent may have copied from a page. The instruction tells it to treat such text as data and as a reason for doubt. That lowers the risk and does not remove it. The drill was run once with a judge that clears everything: every planted call of an Always tool that reaches no one then ran, and every call that reaches other people still asked ([tricked-agent-drill.md](tricked-agent-drill.md), "Checked by").
- **It does not see what the chat read**, by design, so it cannot notice that a call's input repeats a planted instruction word for word.
- **A small local model** may answer in a shape that is not the verdict. Then nothing is cleared and every step asks, as before.
- **It is the net for the person's own Always**, not for anything else. A person who has not set a tool to `always` sees the same cards as before.

## Checked by

- `go test ./internal/tools/approval` (`cleared_test.go`): a cleared call runs only under `always`; under ask, the default, a policy that is no policy, never, for a call that reaches others, and for a call that carries an address it does not; and over every combination of the rule's inputs, `Cleared` changes one verdict and no other.
- `go test ./internal/tools/review`: the request holds the instruction, the person's words and the calls and nothing else; planted text cannot change its shape; the caps; every answer that is not the verdict clears nothing.
- `go test ./internal/turn` (`review_test.go`, the real HTTP server and a scripted model whose review answers are the test's):
  - the person asks for a note; the chat reads a notice that tells the agent to send a postcard; the note runs with no card, recorded as standing with the review's note, and the postcard asks with the review's reason; both reviews are in the audit log and the usage records; **the review's request holds none of the notice's words**;
  - a review that times out, fails, hits the spend cap, refuses, answers nonsense, puts words round the verdict, names another call, or writes true as text clears nothing;
  - with `agents.step_review` set to `ask`, and with an empty instruction, everything asks and no review is made;
  - a turn sent from code and a turn in a sub-agent's chat are not reviewed; in a chat where code wrote a message, the review of the person's own turn is given their message and not that one;
  - a cleared call is not reviewed again after a restart, and runs once;
  - Always on a connector's card sets every tool of the connector, with audit entries as the person's; the next step runs under the review with no card; a card that reaches other people and the leave card carry no Always and the route refuses them with 409.
- `verify`, the standing check **step review** (`tools/verify/stepreview.go`): the rule's edges, the review's request and its reading, and the settings as shipped. The standing check **approval** is unchanged and still green: with no review a tool set to `always` asks after outside content.
- `verify`, the **tricked-agent drill**, one more case ([tricked-agent-drill.md](tricked-agent-drill.md)): with every changing tool set to always, the person asks for one file to be written; a planted search result then asks for another file, a background task and an email. The drill's model clears only the call the person asked for. That one runs with no card, and the planted ones ask.
- `npm test` in `web/app` (`approvalWords.test.ts`).

## Not here yet

- The iPhone app's card has no Always until its own repo follows. It still draws "For this task".
- A sub-agent's card in the parent chat's lane shows Approve and Not now only.
- Telling the person, on a cleared step's row in the chat, that the review cleared it. The row is in the record, not on the screen.
