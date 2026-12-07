# Research mode

Folders: `internal/research`, the citation check `internal/research/cite`, the sub-agents' side in `internal/subagents/direct.go`, one function in `internal/unattended/budget.go`, and the screen in `web/app/src/Research.tsx`

A person asks a question with the Research control, and Keystone works it into a long report from many sources, in the background, within a budget of its own: a plan that splits the question into parts, a sub-agent for each part that searches the web and reads pages, and one report with numbered citations to the sources those sub-agents read, saved as a Markdown artifact in the chat, with a short summary as the reply. The plan's words: a long multi-source report built by sub-agents.

Built in P8-04. Decisions [0520](decisions/0520-research-is-three-steps-run-by-code-on-turns-and-sub-agents.md) to [0525](decisions/0525-the-note-is-written-before-the-report-is-saved.md) say why it is built this way.

## The shape

**A research task is not a second loop beside the turns.** It is a row in `research`, worked by a goroutine under the turn runner as a background task is ([jobs.md](jobs.md)), and its three steps are built on what is there (decision [0520](decisions/0520-research-is-three-steps-run-by-code-on-turns-and-sub-agents.md)):

| Step | What it is | What comes of it |
| --- | --- | --- |
| **Plan** | One ordinary turn ([turns.md](turns.md)) of a chat of the task's own, "Research: …", sent under the task's own request id. Its message is `agents.research_plan_prompt` and the question. | The reply is read as a list, one part a line, "title: what to find out", at most `agents.research_parts`. A reply with no such line is one part, the question itself. |
| **Parts** | One sub-agent ([sub-agents.md](sub-agents.md)) for each part, started by Keystone's own code, each in a chat of its own with one message: `agents.subagent_brief`, its task, `agents.research_part_brief` and the question. `agents.subagents_at_once` of them work at the same time. | Each searches with `web_search` and reads with `web_fetch` ([web-search.md](web-search.md)), and recall adds what the person's knowledge store may give that chat, as in any chat ([knowledge-recall.md](knowledge-recall.md)). Its last reply is its findings. |
| **Report** | One more turn of the task's chat. Its message is `agents.research_report_prompt`, the question, each part's findings, and the numbered sources. | The reply is the report. Its citations are checked, the sources it cites are listed by Keystone, and it is saved. |

So every model call and tool call is a turn's: it streams, it is kept in the chat record, it is recorded in the audit log, it asks under the approval policy, it is held by the sensitive rules, and it is stopped the way a turn is. The person can open the task's chat and each part's chat and read every step.

**When it ends**, a note is written in the chat it was started from, as a background task's is: "Research “…” is done.", the summary with its citations, where the report is, how many sources it cites of how many were read, and what it spent. Then the report is saved as a Markdown artifact of that chat ([artifacts.md](artifacts.md)), so it opens in the panel beside the chat, keeps its versions, and a later turn can read or change it with the artifact tools. A task that was stopped or did not finish writes a note that says so.

## Sources and citations

**A source is one a part's recorded search or fetch returned**, and nothing else (decision [0521](decisions/0521-a-source-is-one-a-parts-recorded-web-result-returned.md)). When the parts have ended, Keystone reads each part's chat record: every `tool_result` of a `web_search` or `web_fetch` call that is not an error and carries the outside mark is read with `web.Sources`, the reader the chat screen's citations use. A number a model wrote with no such result behind it names nothing; so does another tool's result, a failed call, and a source written inside a page's own text.

**The numbering.** Each part's tools number its sources from 1 in its own chat. Keystone numbers them once across all parts, by part and then by the part's own number; a page two parts read is one source; a page a search found and a fetch then read is one source, marked as read in full. Each part's findings are rewritten to those numbers before the report step reads them, and a citation in the findings that names no source its part read is taken out there.

**The check**, `internal/research/cite`, plain functions on text and numbers that import nothing of Keystone's:

- `cite.Check(report, read)` takes every citation that names no source in `read` out of the report, renumbers the ones left from 1 in the order they first appear, and returns the sources they name and the numbers that named nothing.
- A citation is one or more numbers in square brackets: `[3]`, or `[3, 5]`. A Markdown link's text, a reference's definition and a fenced code block are left as they are. Two numbers side by side that became one source are written once.

**The report as saved** is: a title and the question; the model's text with its citations checked; `## Sources`, written by Keystone from the sources the report cites, each a link, and "read as a search result's extract" where the page itself was not fetched; and `## About this report`: how many parts and sources, how many citations were taken out, any part that did not finish and why, and the budget when it was reached. A list of sources the model wrote at the end anyway is taken off first.

The task keeps the sources the report cites (`sources`), how many were read (`sources_read`) and how many citations were taken out (`dropped_citations`), and the note says all three.

## What it is sent with the question

A task works in a chat of its own, so it sees nothing of the chat it was started from. A question asked in the middle of a chat often names nothing by itself, so the end of that chat goes with it (decision [1006](decisions/1006-research-is-sent-the-chat-before-its-question-and-unattended-calls-keep-a-smaller-reply-room.md)): its messages as text, newest kept, up to `agents.research_chat_context_chars` characters (6,000), no one message more than half, the question's own message left out. It is taken once when the task starts and kept on its row (`chat_context`, `internal/research/context.go`), and sent under the question to the plan, each part and the report, headed as context and not as instructions. 0 sends the question alone. The chat's marks go with the task as before.

A question may name no subject of its own: "research this" after two turns about one thing. The heading above the chat says whose subject it has then (decision [1023](decisions/1023-the-agents-browser-can-start-as-a-regular-browser-on-a-desktop-of-its-own.md)): what the chat was about, and never the words of the question. The person can read what a task was sent in the first message of its own chat, "Research: …".

## Its budget

Each call of a task asks for at most `agents.unattended_max_output_tokens` output tokens, 8,000 as shipped ([unattended-spend.md](unattended-spend.md)): the budget is asked about the most a call could cost, and with a model's own limit that sum alone was more than $3 for the largest model, which was refused before anything was spent.

**One sum for the whole task**: the person's setting `agents.research_budget_usd`, $5 as shipped (raised from $3 by the owner on December 2, 2026) against a task's $1, or `budget_usd` on the start route. `GET /research` gives it, so the Research control shows it before a task starts (decision [0522](decisions/0522-a-research-tasks-budget-is-one-sum-split-between-its-runs.md)).

The task and each of its parts are unattended runs ([unattended-spend.md](unattended-spend.md)), each with a request id and a budget of its own, so the gate, the fallback at the cap and the notices hold for every call with nothing more. The sum is split so the runs together can never spend more than it:

1. The task's own run is registered with the whole budget, and its plan is sent.
2. Before the parts start, the task's run is lowered to `agents.research_report_share_percent` of the budget (or what the plan spent, if that was more), and the rest is split evenly between the parts as each sub-agent's budget.
3. When every part has ended, the task's run is raised to the budget less what the parts spent: what they did not spend goes to the report.

`unattended.SetBudget` is the one new function there. A part's budget is a share of a budget the person set, so it is not held to `agents.subagent_budget_usd`, which limits what a model may give a sub-agent.

**At its budget a task stops cleanly with what it has, and says so:**

| What the budget, or the monthly cap, refused | Then |
| --- | --- |
| The plan | The task fails with `spend_cap`: "The research stopped at its budget before it found anything." and the refusal. With a local model in the person's chain and `agents.unattended_fallback` on, that model plans instead. |
| A call of a part | The part goes on with a local model in the chain, or ends with what it had written. The task goes on with what its parts have. |
| The report | With a local model in the chain, that model writes it. Otherwise Keystone puts the report together from the parts' findings, as each wrote them, with the same check on its citations. |

In each case `at_budget` is set, the report's "About this report" and the note say "The research reached its budget of $…, having spent $…, so it stopped there: this report is what it had found.", and a model that stood in is named.

## Asking at its budget

Since decision [1007](decisions/1007-research-asks-at-its-budget-before-a-call-is-refused.md), a call the budget of a task's run would refuse is not refused at once. `research.BudgetGate` (`internal/research/budgetask.go`) wraps the turn's gate: the call waits, the task's row is marked as asking (`budget_ask`), and its card shows two answers.

| Answer | Then |
| --- | --- |
| **Add more and continue** | The budget is raised by `agents.research_budget_add_usd` ($5), shared evenly between the runs whose calls were waiting, and each call is asked of the gate again. It asks again if the new budget is reached. |
| **Finish with what it has** | The calls are refused as in the table above, and the task does not ask again. |
| None within `agents.research_budget_ask_wait` (30m) | The same as finish. |

`agents.research_budget_ask`, on as shipped, switches the ask off for a person. The monthly cap is asked before the budget and is never asked about here. The answer is `POST chats/{id}/research/{research}/budget` with `{"answer": "add"}` or `{"answer": "finish"}`; a task that is not asking answers 409. While it asks, a task reads as waiting, its progress "At its budget: waiting for you", with `budget_ask` holding what a yes would add and the budget's own refusal. `budget_added_micros` is what the answers have added. The gate itself is unchanged: no call is sent that it did not let through.

## The fixed rules

| Rule | How it holds |
| --- | --- |
| 1, tenant isolation | Every row, chat, turn, sub-agent, artifact and route is the signed-in person's store's. The routes are walked by `tenant isolation` and the isolation drill. |
| 2, approval | Everything fetched is outside content. A part's side effect asks in its own turn, under the same rule as any turn. The task's chat starts marked as having read outside content when the chat it was started from had (`carry.Down`); it is marked before the report step can run, since that step reads what the parts read; and the chat that gets the note is marked before the note is written, and the report is saved only after (decision [0525](decisions/0525-the-note-is-written-before-the-report-is-saved.md)). Nothing a part returns, and nothing in a report, can approve anything. |
| 3, sensitive content | A task started from a held chat is held from its first call, and so is each of its parts (`carry.Down`), so only models that may read sensitive content serve it; `web_search` and `web_fetch` are off in a held chat, as everywhere, so it reads nothing from the web. A part that was sent sensitive content gives its findings only to a task whose own chat is held (`carry.Up`). A task whose own chat was sent sensitive content, started from a chat that is not held, keeps its report and its summary in its own chat, and the note says so in Keystone's words alone (decision [0524](decisions/0524-a-held-tasks-report-stays-in-its-own-chat.md)). The report of a held chat is a sensitive artifact. |
| 4, call recording | Every model call and tool call is a turn's, recorded under the task's request id or its part's. |

`internal/research` enforces no fixed rule of its own: it calls the guards, `internal/subagents/carry`, the turn runner's marks and `recall.Held`. `internal/research/cite` reads no setting.

No memory pass reads the task's own chat (`Runner.SkipMemory`): its messages are Keystone's prompts and what the parts read on the web, not the person's words. A task started from an incognito chat works in incognito chats.

## Stop, the pause switch and a restart

- **Stop**: `POST …/stop` writes the stop on the task; its goroutine stops the turn under way and every part still working, and ends it as `stopped`. No report is written. Stopping the plan's or the report's turn in the task's own chat stops the task too. Deleting the chat a task was started from deletes the task and stops what it had under way.
- **The switch that pauses every agent** (`agents.paused`), read at every look: the task's own turn is stopped, its parts are ended by their supervisor as any sub-agent is (decision 0484), and the task reads `paused`. A task started meanwhile is held and calls nothing. When the switch goes off, the task sends its plan or its report again, or goes on to its report with what its parts had (decision [0523](decisions/0523-a-task-goes-on-with-what-its-parts-had.md)).
- **A restart**: the turn runner closes a turn that was running as interrupted, and the sub-agents' `Recover` ends the parts that were working. `research.Runner.Recover`, which runs next, starts each unfinished task's goroutine: a plan or a report that was cut short is sent again, and a task whose parts were cut short goes on to its report with what they had. The report says which parts did not finish. A note or a report not yet written is written, once.
- The task's own chat takes at most `agents.research_max_rounds` turns; past that it fails with `round_limit`.

## The routes

Every path starts with `/api/v1`. `{id}` is a chat's id: the one the task was started from, or its own. `{research}` is a task's id, sixteen hex characters.

| Route | Request | Reply |
| --- | --- | --- |
| `GET /research` | | `Terms`: `budget_micros`, `parts`, `sources_per_part`, `report_words`, `open`, `open_max`, `paused`. What a task started now would run with. |
| `GET /chats/{id}/research` | | `ListReply`: `research`, the tasks started from the chat or working in it, oldest first. |
| `POST /chats/{id}/research` | `StartBody`: `question`, and optionally `title` and `budget_usd`. | `Research`, 201. |
| `GET /chats/{id}/research/{research}` | | `Research`. |
| `POST /chats/{id}/research/{research}/stop` | No body. | `Research`, as it stands after the stop. |

| Code | Status | Meaning |
| --- | --- | --- |
| `not_found` | 404 | No such chat or task in this person's record. |
| `bad_request` | 400 | No question, a budget that is not a number of dollars, or a start from a task's own chat. |
| `too_many_research` | 429 | The person has `agents.research_open_max` tasks under way. |

There is no stream: the progress view reads one task about once a second while it is under way, and the steps themselves stream on their own turns.

### `Research`

| Field | Meaning |
| --- | --- |
| `id`, `chat_id`, `work_chat_id` | The task, the chat it was started from, and its own chat. |
| `title`, `question` | Its name in a few words (the first words of the question when none was given), and what was asked. |
| `status` | `queued`, `running`, `paused`, `done`, `stopped` or `failed`. |
| `stage` | `plan`, `parts` or `write`, while it has not ended. |
| `progress` | Where it is, in a few words: "Planning the parts", "Researching: 1 of 3 parts done", "Writing the report", "Paused: …", "Done". |
| `waiting` | A call of its own turn, or of a part's, waits for the person's approval. |
| `budget_micros`, `spent_micros`, `at_budget` | The whole task's budget, what it and its parts have spent, in millionths of a US dollar, and whether it reached its budget. |
| `plan` | The parts the question was split into: `title` and `task`. |
| `parts` | The sub-agents, one for each part, each a `Subagent` as [sub-agents.md](sub-agents.md) has it: its state, where it is, its steps, its spend, its chat. |
| `sources`, `sources_read` | While it works, every source the parts have read so far, numbered across them. Once the report is written, the sources it cites, numbered as it cites them: `n`, `title`, `url`, `part` (the first part that read it) and `fetched`. `sources_read` counts every source read. |
| `dropped_citations` | The citations taken out because they named no source a part read. |
| `summary`, `notice` | What the note says of the report; and what else the person is told: a part that did not finish, a model that stood in. |
| `artifact_id`, `artifact_chat_id` | The report, and the chat it is in: `chat_id`, or `work_chat_id` when the report may not go there. |
| `error` | On a failed task, `code` and `message`. The codes are `nothing_found`, `round_limit`, `chat_deleted`, `failed`, and the code of the turn its plan failed with (`spend_cap`, `no_model`, `sensitive`, …). |
| `note_message_id`, `created`, `started`, `ended` | |

## On the screen

`web/app/src/Research.tsx`, `researchCalls.ts` and `research.css`, with lines in `Chat.tsx` and `Tasks.tsx` and one word in `Subagents.tsx`. Provisional on the agent mockups (P1-05): there is no mockup for any of it, so it is built from the tokens in `design/README.md` and from the task card, the sub-agents' lanes and the artifact card. [web.md](web.md) has the calls.

- **The Research control**: a switch beside the composer's pickers, on the new chat screen and in a chat. On, it is outlined in the accent, and a line above the composer says what the next message will start: "It may spend up to **$3.00**, splits the question into up to 4 parts, each reading about 4 sources, and writes a report of about 1,200 words with its sources cited. It runs in the background. Files are left out.", from `GET /research`, and that it waits when every agent is paused or as many tasks as the person may have are under way. The next message sent is then the question: no turn is sent, the control goes off, and a refused start says why under the conversation. Where the composer's row is narrow the hint beside it gives way on one line, and on a phone the control is its icon alone.
- **The card of a task under way**, under the conversation, read about once a second: "Research", its title and state (Planning, Researching, Writing, Paused, Waiting for you), the question, where it is with its spend against its budget ("Researching: 1 of 2 parts done · $0.00 of $3.00"), the plan, then a lane for each part, which is the sub-agents' own lane with its state, steps, result, approval card and Stop, the sources found so far, each a link with its site and the part that read it, a link to its own chat, and **Stop**. A card that has just appeared is scrolled into view.
- **The note**: a message that is a research task's note is drawn as "Research report" (or "Research" for one that stopped or did not finish), with "stopped at its budget" when it did, the note's words with each citation a small numbered link to its source, the report's card, which opens the artifact beside the chat, the sources the report cites, "Show the 2 parts" for the lanes, a link to the task's own chat, and Copy. A report kept in the task's own chat has a link there in place of the card.

Seen in a browser on November 26, 2026, on a throwaway server built from this branch on port 7955 with a data folder inside the worktree (removed afterwards), put together as `internal/app` puts it, with an invented search key in the test tenant's vault and the search pointed at a stand-in on this machine, on port 7956, that waited some seconds before answering; signed in as the test tenant, with the recorded research. From the new chat screen and from a chat: the control and its line with the budget before anything started; the card with its two lanes at work, then one done and one working, and the sources found; the note with its two citations as links, the report's card, the sources and the parts; the report open beside the chat, with its Sources and About sections; the same after a reload; in dark and light; at phone width with no sideways scroll; and Stop from the card, after which the note said the research was stopped. The only console errors were the sign-in probe's 401s. It has not been seen with a real model or the real web.

## The card, and research suggested before the reply (P8-07)

Files: `internal/research/card.go` and `cardroutes.go`, `internal/turn/research.go`, `internal/router/kind.go`, `internal/adapters/fake/asked.go`, and on the screen `web/app/src/ResearchOffer.tsx`, `researchOfferWords.ts` and `research-offer.css`. The design is `docs/plan/SPEC-research-suggested.md`, "The card" and "Suggested before the reply". Decisions [0800](decisions/0800-the-kind-question-rides-on-the-verdict-and-no-verdict-means-no-suggestion.md) to [0805](decisions/0805-about-how-long-is-an-estimate-from-a-setting.md) say why it is built this way.

**Every way of starting research but the Research switch goes through one card in the chat.** It shows the question as research would take it, the plan as its parts, the budget (`agents.research_budget_usd`), about how long it will take, and a line on why research was suggested, and asks: **Start research**, **Just answer**, or **Edit plan** (change, add or remove parts, then start). The Research switch still starts research at once, with no card.

**The plan is made before the card asks.** A card's task is an ordinary task (decision [0801](decisions/0801-a-cards-task-is-an-ordinary-research-task-that-waits-after-its-plan.md)) with `card` set to `waiting`: its plan step runs at once, as any task's does, under its own request id and budget, so the person sees real parts, and the plan's cost is recorded either way and counts against the budget if they start. Once the plan is read the task waits, with no goroutine, and does not count against `agents.research_open_max`. The card says "Making a plan first" until then, and offers Start research and Edit plan only once the plan is there. A card left unanswered does nothing: nothing beyond its plan starts without an answer, which is the approval policy's rule for starting a task (decision 0295).

| Answer | What happens | `card` | The verdict's `research_answer` |
| --- | --- | --- | --- |
| Start research | The task goes on to its parts with the plan as made, as a task the switch started does. | `started` | `started` |
| Edit plan, then start | The same, with the person's parts: from one to the task's most, each a title and what to find out, tidied (a part with neither is left out, a missing title or task filled from the other). | `edited` | `edited` |
| Just answer | The task ends as `stopped`, unstarted, with no note; a plan still being made is stopped. A card in place of the reply also sends an ordinary turn, a retry of the card's message, so the answer is a branch beside the card (decision [0802](decisions/0802-the-card-stands-in-place-of-the-reply-and-just-answer-is-a-branch-beside-it.md)). | `answered` | `answered` |

A second answer is refused, `409 answered`; Start research before the plan is read, `409 plan_not_ready`; a start with as many tasks under way as the person may have, `429 too_many_research`.

### Suggested before the reply

On Auto, the router's verdict asks the decision model one more question about the person's message, `kind`: `answer`, `search` or `research`, on the same decision call ([router.md](router.md); decision [0800](decisions/0800-the-kind-question-rides-on-the-verdict-and-no-verdict-means-no-suggestion.md)). It is asked only when `research.suggest` is on and the turn is the person's own new message: not a retry, not "Try a stronger model", not a turn going on after an approval, not an unattended run's turn, and not in a research task's own chat (decision [0803](decisions/0803-the-turn-reaches-research-through-a-hook-the-research-runner-gives-when-bound.md)). A message with no verdict (a chat off Auto, one step left, a timeout) has no kind and no suggestion.

| The verdict says | The turn |
| --- | --- |
| `research`, at or over `research.suggest_confidence` | The research runner makes a task for the card, whose plan starts at once. The turn writes Keystone's short card message (`turn.CardText`) as its reply, with no model call, and ends. The screen draws the card in its place. |
| `research`, under the level | The turn answers as always, and its reply carries **Research this instead**, which makes the card (and its plan) for that message, once. |
| `answer` or `search` | The turn answers as always. |

When the card cannot be made (as many tasks under way as the person may have), the turn answers and its reply carries the action, which says why when it is tried. A held chat's research is held from its first call, as research mode's always is.

**The verdict keeps it**: `router_verdicts` gains `kind` and `kind_probability` for every message it was asked of, `research_offer` (`card` or `action`), `research_id` (the task made for the card) and `research_answer`, so suggestions can be measured like the router's other answers. The inspector's verdict (`turn.Verdict`) carries all five.

### The routes

| Route | Request | Reply |
| --- | --- | --- |
| `GET /chats/{id}/research` | | `ListReply` gains `offers`: the turns research was offered on, oldest first, each `turn_id`, `verdict_id`, `offer` (`card` or `action`), `probability`, `research_id`, `answer`, `user_message_id` and `reply_message_id`. |
| `POST /chats/{id}/research/cards` | `CardsBody`: `turn_id`, a turn whose reply carries "Research this instead". | `Research`, 201 when made, 200 when that turn's card was made before. 400 for a turn that offered no research below its reply. |
| `POST /chats/{id}/research/{research}/start` | `CardStartBody`: optionally `plan`, the parts to start with (Edit plan). No body starts with the plan as made. | `Research`. |
| `POST /chats/{id}/research/{research}/answer` | No body. | `AnswerReply`: `research`, ended unstarted, and `turn`, the turn that answers the message when the card stood in place of the reply. |

`Research` gains `card`, on a task made for the card: `state` (`waiting`, `started`, `edited`, `answered`), `offer`, `turn_id`, `verdict_id`, `probability`, `ready` (the plan is made and the card asks), `why` (Keystone's words: "Suggested because Auto read your message as one for research, 86% sure.", or "Opened from “Research this instead” below the reply.") and `minutes`, about how long: the plan's parts in rounds of `agents.subagents_at_once`, and one round more for the report, each `research.minutes_per_part` (decision [0805](decisions/0805-about-how-long-is-an-estimate-from-a-setting.md)). Its `progress` reads "Making the plan", "Waiting for your answer" or "Answered instead".

### On the screen

Provisional on the agent mockups (P1-05): there is no mockup of the card, so it is drawn from the tokens in `design/README.md`, after the approval card, which asks in the same way.

- **In place of the reply**: when the chat's research list names the turn's offer as a card, the reply is drawn as the card. Until the page has it, the reply's own words stand in.
- **Below a reply** that carries the action: **Research this instead**, beside the reply's actions; pressed, the card is drawn there.
- **The card**: "Research", what it asks ("Making a plan first", "Research this?"), the question, a line with the turning mark while the plan is made, then the plan, the budget ("Up to $3.00") and the time ("About 6 minutes, in the background"), why, and the three answers. Edit plan turns the plan into fields, each part a title and what to find out with a remove button, and "Add a part" up to the most parts, then "Start with these parts" or Cancel. A refused answer says why under the buttons. Once started the card is the task's own card, under way, and then a line that its report or its note is further down; answered, a line saying so.
- `researchUnderWay` reads a card while its plan is made and once it starts, and not while it waits or once it is answered; a card's task is drawn at its reply, never under the conversation.

### In code

    turns.SetResearchOffers(r)                    // done by r.Bind(turns)
    r.MayOffer(ctx, store, chatID, requestID), r.Offer(ctx, store, turn.ResearchOffer{...})
    r.OpenCard(ctx, store, chatID, startedRequest, actor, research.CardsBody{TurnID})
    r.StartCard(ctx, store, chatID, id, research.CardStartBody{Plan})
    r.AnswerCard(ctx, store, chatID, id, startedRequest, actor)
    turn.ResearchOffersOf(ctx, store, chatID), turn.ResearchOfferAt(ctx, store, chatID, turnID)
    turn.SetResearchOffered(ctx, store, verdictID, researchID), turn.SetResearchAnswer(ctx, store, verdictID, answer)
    router.Input{..., Kinds: router.Kinds}        // Record.Kind, Record.KindProbability

**For P8-08 and P8-09.** `propose_research` makes its card with `Runner.Start` and a `cardStart` of its own offer (or a sibling of `Offer`), and the answers, the routes and the screen are the same; `SetResearchAnswer` with no verdict changes nothing. P8-09 adds `extend` to the kinds the turn gives `router.Input.Kinds`.

## Proposed in the middle of a reply (P8-08)

Files: `internal/turn/proposeresearch.go`, `internal/research/propose.go`, the migration `20261129T121500_research_proposals.sql`, `internal/loadtest/propose.go`, and on the screen `web/app/src/proposedWords.ts`, with added lines in `internal/turn/approvals.go`, `tools.go`, `context.go`, `policies.go` and `research.go`, `internal/research/card.go` and `routes.go`, `internal/loadtest/fast.go`, `internal/app/tools.go`, `web/app/src/Conversation.tsx`, `researchCalls.ts` and `steps.ts`. The design is `docs/plan/SPEC-research-suggested.md`, "Proposed in the middle of a reply". Decisions [0920](decisions/0920-propose-research-always-asks-and-its-asking-is-the-research-card.md) to [0923](decisions/0923-when-to-propose-is-a-paragraph-beside-the-one-on-asking-when-unsure.md) say why it is built this way.

**The tool.** `propose_research`, input `question` (the question as research would take it, standing alone) and `reason` (one sentence the person reads on the card), registered when the server has a research runner. It is not read-only and it is Keystone's own (`Inside`). The registry never runs it: no approval is ever made for it, so `tools.Run` refuses it.

**It always asks, and its asking is the research card** (decision 0920). `approveStep` gives `approval.Decide` the call with the policy `ask` whatever the person set (never stays never: the tool is not offered, and a call is refused with the never sentence). Decide says ask, and the call is planned as a proposal: no approval card and no `tool_approvals` row. The policy route refuses `always` for it, `400`, with why. `approval.Decide`, `Check`, `CheckCall` and the fixed rules check are unchanged.

**What a call does** (decision 0921), once the step's other calls are decided, asked about and answered as usual:

| When | The call is answered (recorded as `refused`, not run) | And the turn |
| --- | --- | --- |
| The turn may propose, and the card is made | "Not run by itself: research on this question is proposed to the person on a card in the chat… If they choose Just answer, answer from what you already have, and do not propose research again." | Writes the tool results, then `turn.ProposedCardText` as its reply, and ends (`end`). The model is not called again. |
| A second call in the same step | "Research was already proposed in this reply…" | The same: one card a step. |
| The card cannot be made (as many tasks under way as the person may have, or anything else) | "Research could not be proposed: <why>. Answer from what you have…" | Goes on: the model is called with the answer. |
| A turn that answers a proposed card (a retry of the card's message: Just answer) | "The person chose Just answer on the research card…" | Goes on. |
| A research task's own chat, an unattended run's turn, no research runner | "Research cannot be proposed here…" (the tool is not offered there) | Goes on. |

**The card** (decision 0922) is P8-07's card task, made by `Runner.Propose` through `Runner.Start` with a card of offer `card` and no verdict, so its plan is made at once and nothing more starts without the person's answer. The same call is given the same card. `research_proposals` keeps the task, the chat, the turn, the call and the agent's reason; the card's `why` reads "Proposed by the agent in the middle of its reply: <reason>". The answers and routes are P8-07's: Start research and Edit plan start it; Just answer ends it unstarted and sends a retry of the card's message, so the reply goes on from the tool's answer as a branch beside the card. `research.suggest` does not touch proposals.

**Where it is offered.** Only where someone can answer the card: the research runner is bound to the turn runner and its `MayOffer` says yes (not a research task's own chat, not an unattended run's turn: a sub-agent's, a research part's, a background task's, a schedule's). It stays offered in a turn that answers a proposed card, whose history holds the call, and a call there is refused.

**The standing instruction** (decision 0923): `agents.propose_research_text`, added to the standing instructions of a call that offers `propose_research`, as a paragraph right after `agents.ask_when_unsure_text` (`withProposing`, beside `withAsking`); the load test's fast path adds it the same way. Empty sends none.

**The routes.** No new route. `GET /chats/{id}/research` lists proposals first among `offers`, each with `offer` `card`, `proposed: true`, `turn_id`, `research_id`, `answer` (from the task's card), `user_message_id` and `reply_message_id` (the card's message), and no `verdict_id` or `probability`. `turn.ResearchOffered` gains `Proposed`.

**On the screen** (provisional on the agent mockups, P1-05, as the card is): a reply with a proposal is drawn as it is, its steps and words, and the card stands in place of the card's message. The step reads "Proposed research on “…”", with "on the card" on its right, or "not proposed", never "failed" (`proposedWords.ts`).

Seen in a browser on November 29, 2026, on a throwaway server built from this branch on port 7997 with a data folder inside the worktree (removed afterwards), signed in as the test tenant with its recorded turns (`fixtures/test-tenant/turns/research-proposed.json`): the agent's words, the step "Propose research on …", and the card after it with the recorded plan's two parts, "Up to $3.00", "About 6 minutes, in the background" and "Proposed by the agent in the middle of its reply: Each harbour keeps its own timetables…"; then Just answer, after which the reply read the agent's words, the step and the recorded answer from what it had, with no card.

In code:

    turn.AddProposeResearchTool(reg)            // internal/app, when the server has a research runner
    turn.ProposeResearch()                      // the tool, for a registry put together by hand
    r.Propose(ctx, store, turn.ResearchProposal{ChatID, TurnID, CallID, RequestID, Actor, Question, Reason}) // turn.ResearchProposer
    turn.ProposeResearchTool, turn.KeyProposeResearch, turn.ProposedCardText

## Tables

In `internal/tenant/migrations/20261126T073341_research.sql`, and the card's columns in `20261128T183000_research_suggested.sql`: on `research`, `card`, `card_offer`, `card_turn_id`, `verdict_id` and `card_probability`; on `router_verdicts`, `kind`, `kind_probability`, `research_offer`, `research_id` and `research_answer`.

P8-09's in `20261129T120000_research_follow_ups.sql`: on `research`, `extends`, `extend_artifact_id`, `extend_version`, `extend_title` and `extend_base`, the report a task that extends one builds on.

| Table | Holds |
| --- | --- |
| `research` | One row for each task: its two chats, title and question; its status, stage, and whether the switch holds it or a stop was asked; its own request id, the call that started it, its actor and model; its budget and spend, and the settings as it started (parts, sources for each, the report's length); its plan, the turns of its plan and its report, and the name of its batch of sub-agents; the sources and how many were read and taken out; the report as saved, its summary, whether it reached its budget and what else the person is told; the artifact and the chat it is in; its error; and the turn and message of its note. It goes with the chat it was started from; its own chat and its parts' stay. |
| `research_proposals` | One row for each card the agent's `propose_research` made (P8-08, `20261129T121500_research_proposals.sql`): the task, the chat, the turn whose reply is the card's message, the call (unique with the turn), the agent's reason and when. It goes with its task. |

The parts are rows of `subagents`, with the task's chat as the chat they were started from and `research-<id>` as their call.

## In code

    r := research.NewRunner(research.Options{Install, Log, Config, Turns, Subagents, Artifacts, PartChars})
    turns := turn.NewRunner(turn.Options{..., SkipMemory: r.SkipMemory(inner)})
    r.Bind(turns)                         // the first turn runner given stays
    r.Recover()                           // once, when the server starts, after the sub-agents'
    routes = append(routes, research.Routes(r)...)
    r.Start(ctx, store, chatID, startedRequest, actor, research.StartBody{Question, Title, BudgetUSD})
    r.Stop(ctx, store, chatID, id), r.Terms(ctx, store)
    research.Budget(ctx, store)           // the person's budget for one task
    research.ReadConfig(get), research.DefaultConfig()
    cite.Check(report, read), cite.Remap(text, to), cite.Numbers(text), cite.Rewrite(text, to)

`internal/app` does all of this (`newResearch` in `internal/app/research.go`, and lines in `app.go`).

What it added to other parts, each in a file of its own:

    subs.StartParts(ctx, store, chatID, turnID, callID, model, []subagents.Part{{Title, Task, Context, BudgetMicros}})
    subs.Parts(ctx, store, chatID, callID)        // the batch's sub-agents, by place, each with where it is
    subs.StopParts(ctx, store, chatID, callID)    // stops those still working, all at once
    subagents.Ended(a), subagents.ErrPaused
    unattended.SetBudget(ctx, db, requestID, micros)

`StartParts` starts sub-agents for Keystone's own code: no model calls `run_subagents` for them, so each one's budget is the caller's and the limit on what one turn may start does not apply. Everything else is a sub-agent's: its own chat and request id, its registration as an unattended run, the supervisor, the pause switch, the marks carried down, the step limit, the routes and the lanes.

## The local machine

Files: `internal/turn/researchslots.go`, `internal/router/busy.go`, `internal/research/localslots.go`, with lines in `internal/turn/auto.go`, `runner.go`, `config.go`, `internal/router/rules.go`, `router.go`, `verdict.go` and `internal/app/app.go`

Research never takes every slot of the local machine, so live chat on the local model is not stuck behind it (P8-10, built to the recommended answer of one slot in `docs/briefs/research-suggested.md` and **provisional** on the owner's). The design is `docs/plan/SPEC-research-suggested.md`, "The local machine". Decisions [0840](decisions/0840-research-local-slots-are-counted-per-person-in-the-turn-runner-for-the-whole-turn.md) to [0842](decisions/0842-only-research-on-auto-is-counted.md) say why it is built this way.

**What is counted.** A turn on Auto of a research task's own chat (its plan and its report) or of one of its parts' chats: `research.InResearch(ctx, store, chatID)`, given to the turn runner as `turn.Options.ResearchChat`. Since P14-06 a task and its parts are on Auto whenever Auto is offered ([unattended-auto.md](unattended-auto.md)), so each of those turns is routed by the router ([router.md](router.md)). A live chat's turn is never counted, reads no count, and is never moved or refused by research.

**The count** is kept by the turn runner, in memory, for each person, across every research task they have (decision 0840). One slot is one turn: the turn holds its step for every tool step, so it holds its slot from its routing to its end.

| A research turn on Auto | Then |
| --- | --- |
| A slot is free | It takes it before the router is asked, so a verdict asked of a local decision model is inside the slot too. |
| The router chose a step that is not local, or the local machine did not answer and the message was routed again | The slot is given back at once. |
| It runs on a local step | It keeps the slot until the turn ends, however it ends: done, failed, stopped or at a restart. |
| Every slot is taken | It is routed with `router.Facts.LocalBusy`: every local step is skipped (`local_busy`), a local decision model is not asked (rules only, "Rules only: research is using its share of the local machine"), a decision model that is not local chooses among the steps left, and the reply carries the notice `local_busy`. It never waits (decision 0841). |
| Every slot is taken and no other step may take it | It ends at once with the code `local_busy`, which may be tried again, as a down machine ends it with `local_unavailable`. A part that ends so is missing from the report, which says so. |
| Every slot is taken and the machine is down | The down machine says so: `local_down`, `local_unavailable`. |

A held chat is never moved to a hosted step by any of this: `LocalBusy` only takes candidates away, and the router's checks of fixed rule 3 run after it as before.

**Not counted** (decision 0842): research off Auto (no ladder, so no next step: it uses the model named), a research turn going on after an approval (its step was chosen before), "Try a stronger model" asked by the person, and the fallback chain's local model at the cap or a run's budget. The task's budget and the monthly cap hold for whatever answers, as before.

In code:

    o.ResearchChat = research.InResearch                 // internal/app: which chats are research's
    in = r.takeResearchSlot(ctx, s, *t, in)              // internal/turn: before router.Route
    res, err := router.Route(ctx, in)
    r.keepResearchSlot(s, *t, res, err)                  // kept only on a local step
    defer r.giveResearchSlot(s, t.ID)                    // in work: when the turn ends

## Follow-ups on a report (P8-09)

Files: `internal/research/followups.go`, `internal/turn/followups.go`, `internal/router/kindextend_test.go` beside `kind.go`, the migration `20261129T120000_research_follow_ups.sql`, the recordings `fixtures/test-tenant/turns/research-follow-up.json`, with added lines in `internal/research/{card,report,research,routes,runner,stages,store}.go`, `internal/turn/{context,research}.go`, `internal/router/kind.go` and on the screen in `ResearchOffer.tsx`, `researchOfferWords.ts` and `researchCalls.ts`. The design is `docs/plan/SPEC-research-suggested.md`, "Follow-ups on a report". Built to the owner's assumed answer in `docs/briefs/research-suggested.md` and **provisional** on it. Decisions [0930](decisions/0930-a-follow-up-on-a-report-is-a-fourth-kind-asked-only-in-a-chat-with-one.md) to [0934](decisions/0934-an-extension-writes-one-version-once-and-its-own-note.md) say why it is built this way.

**A chat's finished report** is the newest research task of the chat that is done and whose report is an artifact of that chat, read at its newest version (`Runner.ReportOf`). A held task's report kept in its own chat is not one, and neither is a report whose artifact was deleted. After an extension, the chat's report is the extension's: the same artifact, its newest version.

**A follow-up is one of three things** (decision [0930](decisions/0930-a-follow-up-on-a-report-is-a-fourth-kind-asked-only-in-a-chat-with-one.md)). In a chat with a finished report, the verdict's kind question offers a fourth choice, `extend` (`router.KindsAfterReport`), on the same decision call; everywhere else, P8-07's three.

| The verdict says | The turn |
| --- | --- |
| `extend`, at or over `research.suggest_confidence` | The research runner makes a task for the card that extends the report, whose plan starts at once. The turn writes Keystone's card message (`turn.ExtendCardText`) as its reply and ends. The screen draws the card in its place. |
| `extend`, under the level | The turn answers from the report, and its reply carries **Extend the report instead**, which makes that card once. |
| `research` | P8-07's card, for a new task and a new report. |
| `answer` or `search` | An ordinary turn, which carries the report. |

**Answered from the report** (decision [0931](decisions/0931-every-turn-of-a-chat-with-a-report-carries-it.md)). Every turn of a chat with a finished report carries its newest version in its context, on Auto or not: an attached item in the standing part, under `research.followup_report_heading`, cut at `research.followup_report_chars`, packed like any attachment. The turn inspector names it `artifact:<id>`. A sensitive report reaches only a call whose every model may read it.

**The task that extends a report** (decision [0932](decisions/0932-an-extension-is-an-ordinary-research-task-that-builds-on-the-version-it-read.md)) is an ordinary task made for the card, with at most `research.extend_parts` parts (Edit plan holds to them) and a budget of `research.extend_budget_usd`. It keeps the report it builds on: the task, the artifact, the version it read when it started, its title and its text (`extends`, `extend_artifact_id`, `extend_version`, `extend_title`, `extend_base` on `research`, read by a query of their own). Its plan step is sent `research.extend_plan_prompt`, the report and the follow-up; each part the part brief, the follow-up and the question the report answered; its report step `research.extend_report_prompt`, the follow-up, the report, the findings and the sources.

**The new version** (decision [0933](decisions/0933-the-new-version-is-the-report-and-one-new-section-numbered-after-it.md)). The report step writes one new section. Keystone writes the version:

1. the report's text up to `## Sources`, as the version built on had it;
2. the new section, its citations checked: a source of the report keeps its number, a new source gets the next number after the report's highest in the order the section first cites it, and a number that names neither is taken out;
3. `## Sources`: the report's own lines exactly as they were, then the new ones;
4. `## About this report`: its lines as they were, then "Extended on 29 November 2026, from the follow-up “…”: research of 1 part, which read 2 sources, added the section “…” to version 1, citing 1 new source, numbered 3.", then the pass's own notes and the citations it took out.

It is saved once with `artifacts.Update`, after the note, under the task's request id (decision [0934](decisions/0934-an-extension-writes-one-version-once-and-its-own-note.md)); a deleted artifact gets a new one, and a held task keeps what it found in its own chat. The note says the report was brought up to date, the new section's summary, how many sources are new to the report and the spend. The task's `sources` are every source the report now cites.

**The routes** are P8-07's. `Card` gains `extends`, on a card for a follow-up: `research_id`, `artifact_id`, `version`, `title` and `parts` (its most parts). Its `why` reads "Suggested because Auto read your message as a follow-up the report “…” does not answer yet, 82% sure. What it finds goes into the same report, as a new version." or "Opened from “Extend the report instead” below the reply. …". The list's `offers` gain `kind`: `research`, or `extend`.

**On the screen**, provisional on the agent mockups (P1-05) as P8-07's card is: the card reads "Extend the report?" (then "Extending the report", "Extending the report with your parts") with a line naming the report and that its findings are a new version; Edit plan holds to its own most parts; the action below a reply reads "Extend the report instead"; once done, "The report's new version is further down this chat."

In code:

    r.ReportOf(ctx, store, chatID)                 // turn.ChatReport, ok: the chat's finished report
    r.Extend(ctx, store, turn.ResearchOffer{...})  // the card that extends it, in place of the reply
    turn.ReportFollowUps                           // the two above, found on the runner SetResearchOffers holds
    turn.VerdictKind(ctx, store, verdictID)        // "Extend the report instead" opens an extension
    router.KindExtend, router.KindsAfterReport

## Settings

In `settings/agents.json`. `research.ReadConfig` reads the install's, and `app.ReadConfig` calls it. The budget is read from the person's stored value when a task starts, and the number of parts, the sources for each and the report's length are kept on the task as it starts.

| Key | Default | Scope | Meaning |
| --- | --- | --- | --- |
| `agents.research_budget_usd` | 5 | tenant | The most one task may spend on models that are not local: its plan, every part and its report together. |
| `agents.research_report_share_percent` | 30 | install | The share of the budget kept for the plan and the report. The rest is split evenly between the parts. |
| `agents.research_parts` | 4 | install | The most parts a question is split into, from 1 to 12. |
| `agents.research_sources_per_part` | 4 | install | How many sources each part is asked to read. It is what the part is told; its step limit and its budget are what hold it. |
| `agents.research_report_words` | 1200 | install | About how many words the report is asked to be. |
| `agents.research_summary_max_chars` | 700 | install | The most characters of the summary written in the chat as the note. |
| `agents.research_open_max` | 2 | install | The most tasks one person may have under way at once. |
| `agents.research_max_rounds` | 6 | install | The most turns a task's own chat may take: its plan, its report, and one more each time a restart or a pause cut one short. |
| `agents.research_plan_prompt` | see the file | install | The plan step's instructions. `{parts}` becomes `agents.research_parts`. |
| `agents.research_part_brief` | see the file | install | What each part is given beside its task. `{sources}` becomes `agents.research_sources_per_part`. |
| `agents.research_report_prompt` | see the file | install | The report step's instructions. `{words}` becomes `agents.research_report_words`. |

In `settings/models.json`, beside the router's, since P8-10:

| Key | Default | Scope | Meaning |
| --- | --- | --- | --- |
| `research.local_slots` | 1 | install | How many calls to local models one person's research may have at once, across all their tasks. A research turn past it goes to the next step of the ladder and never waits. Zero keeps research off the local machine, and a value below zero counts as zero. Read at every research turn, so no restart. |

P8-07 added three, read when they are used, so none needs a restart:

| Key | Default | Scope | Meaning |
| --- | --- | --- | --- |
| `research.suggest` | true | tenant | On Auto, the verdict also sorts the person's message, and research is suggested on the card or below the reply. Off, the kind is not asked and no card is shown. |
| `research.suggest_confidence` | 0.7 | install | The probability at or over which a message sorted as research shows the card instead of a reply. Under it, the reply carries "Research this instead". |
| `research.minutes_per_part` | 3 | install | The card's "about how long": minutes for each round of parts, and one more round for the report. An estimate only. |

P8-09 added six, read when they are used, so none needs a restart:

| Key | Default | Scope | Meaning |
| --- | --- | --- | --- |
| `research.extend_parts` | 2 | install | The most parts of a task that extends a report, from 1 to 12, and the most Edit plan allows on its card. |
| `research.extend_budget_usd` | 1 | tenant | The most a task that extends a report may spend on models that are not local. |
| `research.extend_plan_prompt` | see the file | install | Its plan step's instructions. `{parts}` becomes `research.extend_parts`. |
| `research.extend_report_prompt` | see the file | install | Its report step's instructions: one new section. |
| `research.followup_report_chars` | 20000 | install | The most characters of a chat's report each of its turns carries. Zero carries none. |
| `research.followup_report_heading` | see the file | install | The words above the report in a turn's context. |

P8-08 added one, read at every model call, so no restart:

| Key | Default | Scope | Meaning |
| --- | --- | --- | --- |
| `agents.propose_research_text` | the paragraph | tenant | Added to the standing instructions of a call that offers `propose_research`, right after `agents.ask_when_unsure_text`: when a few searches have not answered the question and it needs many more sources, propose research, at most once a reply. Empty sends none. To have no proposals at all, set the tool to never. |

`agents.subagents_at_once`, `agents.subagent_max_steps`, `agents.subagent_timeout`, `agents.subagent_result_max_chars` (the most of each part's findings the report step reads) and `agents.subagent_brief` ([sub-agents.md](sub-agents.md)) hold for the parts; `agents.unattended_fallback` and `agents.paused` ([unattended-spend.md](unattended-spend.md)) for the task and its parts; the web tools' settings ([web-search.md](web-search.md)); `artifacts.max_bytes` and `artifacts.title_max_chars` ([artifacts.md](artifacts.md)); and `chats.stream_poll` and `chats.stop_wait` ([turns.md](turns.md)).

## The test tenant

`fixtures/test-tenant/turns/research.json` holds four recorded turns, each answering by words of a shipped prompt, so any question asked with the Research control is answered: the plan (two parts, the museum's opening hours and what is on show), each part (a `web_search`, then its findings, one with a citation it made up), and the report (which cites two sources that were read and one that was not). The test tenant has no search key, so on the shipped server each part's search says "not set up", nothing is read, and the report cites no source and says how many citations were taken out; `verify` stores an invented key and points the search at a stand-in on this machine.

## Checked by

- `go test ./internal/research/...`, with the real HTTP server, the turn runner, the sub-agents' runner, a scripted provider and a stand-in search service on this machine:
  - **A test-tenant research task produces a cited report within its budget** (`TestAResearchTaskProducesACitedReportWithinItsBudget`, the item's proof): the plan is read as two parts; each is a sub-agent in a chat of its own that searches the stand-in; the report step is sent the findings in the research's own numbers, the page both parts read as one source, and no source nobody read; the artifact exists, as Markdown, in the chat that asked; every citation in it maps to a source the stand-in returned and a part's chat recorded, renumbered in the order they appear; the citation a part made up, the one the report made up and the model's own list of sources are gone, and two are counted; the note is the chat's last message with the summary, and the chat is marked as having read outside content; the task's own run and its parts could together spend no more than the budget; the plan, the report and both searches are in the audit log; no memory pass reads the task's chat; and another person gets 404 from every route.
  - **A task at its budget stops and says so** (`TestAResearchTaskAtItsBudgetStopsAndSaysSo`): with a budget too small for its plan it fails with `spend_cap`, says so in the chat, and the paid model is never called; with a budget its plan and its part fit in and its report does not, the report is put together from the part's findings, cited and checked, and the report and the note say it stopped at its budget; with a local model in the chain that model writes the report and the task names it; a negative budget is refused.
  - **A held chat** (`TestAHeldChatsResearchStaysWithModelsThatMayReadIt`): the task's chat and its part's are held, the hosted model is never called, the part's search is refused as a held chat's is and the stand-in is never searched, no citation stands, and the report is a sensitive artifact. **A held task** (`TestAHeldTasksReportStaysInItsOwnChat`): its report stays in its own chat, and the chat that is not held gets Keystone's words alone and no mark.
  - **Stop, the switch and a restart** (`flow_test.go`): Stop ends both parts and writes no report; the pause switch stops the plan step, holds a task started meanwhile with no call made, and both finish when it goes off; a restart while one part worked ends that part, and the task goes on to a report that says which part did not finish; an empty question, a start from a task's own chat and one task too many are refused.
  - **The plain functions** (`report_test.go`): the plan read as a list; the summary; a model's own list of sources taken off; only recorded `web_search` and `web_fetch` results are sources, not a number in a reply, another tool's result, a failed call or a source inside a page's text; a page searched and then fetched is one source read in full; a held part gives a chat that is not held nothing; and the report Keystone puts together.
  - `internal/research/cite`: a citation with no source is dropped and the rest renumbered; with nothing read no citation stands; a group of numbers; a link, a definition and a code block left alone; a part's numbers remapped.
- **The local machine** (P8-10), with stand-in providers for the local and the hosted model and nothing off this machine:
  - `go test ./internal/turn` (`researchslots_test.go`), on the real HTTP server: **with one slot, a second local call of a research task goes to the next step and never waits** (a research turn held inside its local call, a second research turn answered by the hosted step with the notice `local_busy` while the first is still held, the local model called once); **live chat on the local model is answered while research runs** (on the local step, no notice, no slot taken, while the research turn holds its own); the slot given back when the turn ends; zero slots, as the install's value, sending research to the hosted step and leaving live chat on the local one; with only a local step, the second research turn ending at once with `local_busy`, retryable; a research turn on a hosted step holding no slot during its call; and the count itself (take, give back, two people apart, zero and below, two slots).
  - `go test ./internal/router` (`busy_test.go`): local steps skipped as `local_busy` after a down machine's `local_down`, the notice, a local decision model not asked and a hosted one offered no local step, the refusals, and a held chat never moved to a hosted step whatever the verdict says.
  - `go test ./internal/research` (`localslots_test.go`): after a real task, its own chat and both parts' chats are research's; the chat it was started from, another chat, an unknown one and another person's store are not.
  - Not in `verify`: no standing check of its own.
- **The card and suggestions** (P8-07, `card_test.go`), on the real server and turn runner with the test tenant on its recorded ladder, its turns and verdicts the shipped recordings (`fixtures/test-tenant/turns/research-suggested.json` and `research.json`):
  - `TestAMessageSortedAsResearchShowsTheCardFirst`, the spec's proof for the card: a message sorted as research at 0.86 gets the card's message as its reply and no model reply; the offer names the task; the card's plan is the recorded plan's two parts, with the budget, the time and why; nothing beyond the plan starts while it waits, and it is not open; the verdict keeps `kind` research at 0.86, the offer and the task; Start research runs exactly the plan's parts and the verdict keeps `started`; a second answer is refused; another person gets 404.
  - `TestEditPlanStartsWithTheEditedParts`: a plan with no parts or too many is refused; the edited plan is what runs; the verdict keeps `edited`; a card for a turn that offered none is refused.
  - `TestJustAnswerAnswersTheMessage`: the task ends unstarted with no note, the message is answered by an ordinary turn on a branch beside the card, that turn asks no kind, and the verdict keeps `answered`.
  - `TestACardBeforeItsPlan`: with the plan held, Start research is refused `plan_not_ready` and the card reads "Making the plan"; Just answer stops the plan, no part or report is called, no note is written and the message is answered.
  - `TestResearchThisInsteadAndTheSwitch`: a message sorted as research at 0.55 is answered and its reply carries the action; the action makes the card once, for the same task the second time, with its why; Just answer below a reply sends no turn; a research task's own chat is never shown the card; with `research.suggest` off there is no card, no offer and no kind asked.
- **Follow-ups on a report** (P8-09, `followups_test.go`), on the real server and turn runner with the test tenant on its recorded ladder, its turns and verdicts the shipped recordings (`research.json` for the report, `research-follow-up.json` for the follow-ups), and the stand-in search:
  - `TestAFollowUpSortedAsExtendGivesANewVersionOfTheReport`, the spec's proof: after a report, a follow-up sorted `extend` at 0.82 gets the card's message as its reply; the offer is `extend`; the card names the report's artifact and version 1, at most two parts and a $1 budget, with the recorded one-part plan; three parts are refused; Start research runs it, and the same artifact, and only it, has version 2, written under the task's request id; version 1 is unchanged; version 2 is version 1's text, then the new section, in which the report's source keeps `[1]`, the new source is `[3]` and the invented one is gone; the Sources keep the old lines exactly, with the new one after; every citation names a listed source; "About this report" keeps its lines and adds the change, with the follow-up, the section, the version and the new source's number, and the two citations taken out; the note is the chat's last message; and the chat's report is now version 2.
  - `TestAFollowUpSortedAsAnswerIsAnsweredFromTheReport`: a follow-up sorted `answer` gets the recorded answer, no offer and no task, and its call carried the report (`artifact:<id>`, kept); in a chat with no report the same follow-up that sorted `extend` above is an ordinary reply, with no card and no offer.
  - `TestExtendTheReportInstead`: sorted `extend` at 0.52, the follow-up is answered and its reply carries the action; the action opens a card that extends the report, with its why; Just answer sends no turn and the report keeps one version.
  - `TestTheNewVersionIsNumberedAfterTheReport`, the plain functions: a report read back (its text, its sources with escaped titles and addresses, its notes, its highest number, and one with its list taken out); the parts' sources numbered after it, a page it cites keeping its number, and the findings rewritten; the new version with the section's new sources numbered in the order cited, a report's source kept, an invented one taken out, the old lines kept and the change and the pass's notes added; and a section with no heading of its own, or Keystone's own, put under the task's title.
- `go test ./internal/router` (`kindextend_test.go`): the kinds after a report offer `extend` fourth, with words of its own, on the one call, and keep its answer; P8-07's three are unchanged.
- `npm test` in `web/app` (`test/researchOfferWords.test.ts`): the head of a card that extends a report, its line, and the action's words for `extend` and for research.
- **Research proposed in the middle of a reply** (P8-08, `propose_test.go`), on the real server and turn runner with a scripted model that proposes, and the test tenant's recorded exchange:
  - `TestProposeResearchShowsTheCardAndEndsTheStep`, the item's proof: the call shows the card and ends the step (the chat model called once; the reply is the card's message after the call and its answer); the call was offered the tool and the paragraph right after the one on asking when unsure; the answer says "Not run by itself"; the offer is listed as proposed, with no verdict; the card has the plan, the budget and the agent's reason; nothing starts while it waits; no approval was written; the audit log holds the call as refused; neither the plan's call (the task's own chat) nor the parts' calls were offered the tool; Start research runs the plan and the offer keeps `started`.
  - `TestJustAnswerOnAProposedCard`: the task ends unstarted, the reply goes on from the tool's answer as a branch, a second proposal in that turn is refused with no second card, and the offer keeps `answered`.
  - `TestProposeResearchAlwaysAsks`: the route refuses always; always forced into the table still only shows the card, with nothing started; never leaves the tool and the paragraph out, refuses a call made anyway, and makes no card.
  - `TestARecordedProposal`: the recorded agent proposes, the card has the recorded plan and reason, and Just answer gives the recorded answer.
  - `TestTheRegistryRefusesProposeResearch`: `tools.Run` refuses the tool with no approval and never calls it.
- `npm test` in `web/app` (`test/proposedWords.test.ts`): the card's message gives way to the card, and the step's label from the server's words.
- `go test ./internal/router` (`kind_test.go`): the kind question is the verdict's third question on its one call, offers the kinds in order with words, and is kept on the record; not asked, nothing changes; a fourth kind is offered by its id; one candidate asks nothing, and a failed verdict or one with no kind is the rules alone.
- `go test ./internal/adapters/fake` (`asked_test.go`): one recorded verdict answers a request with the kind question and one without, and a request whose question the script does not answer is refused.
- `npm test` in `web/app` (`test/researchOfferWords.test.ts`): the card's words, the time and the budget, its head and the line under an answered card, the edited plan tidied and checked as the server does, and why an answer was refused.
- `go test ./internal/unattended`: a run's budget is changed, and a negative one and a run that is not registered are refused.
- `verify`, the standing check `research mode` (`tools/verify/research.go`): on the real server with the shipped settings and prompts, the test tenant's recorded research gives a Markdown artifact in the chat that asked, every citation in it names a source the stand-in returned to a part's recorded search, the two invented citations are gone and counted, the note is the chat's last message, the runs could together spend no more than the budget, and every call is in the audit log; and an invented person's task on a hosted model, with a budget too small for its plan, asks before it stops, is told to finish with what it has, and stops and says so without calling it. It was seen to fail with the citation check switched off. The routes are walked with every other route: `tenant isolation`, `calls recorded`, `no keys in output` and the isolation drill, whose `pathValue` has `{research}`.

## Not here yet

- **Parts cut short are not run again.** After a pause or a restart the report is written from what the parts had (decision 0523).
- **The task's own chat and its parts' chats stay in the sidebar**, as task chats and sub-agent chats do. The owner's question on sub-agent chats covers them.
- **Operations does not list research tasks.** It lists background tasks and scheduled runs; a research task's run is in the registry as a background task named "Research: …", and its spend is in the usage records.
- **The pause routes' counts** (`working`, `held`) leave research tasks out, as they leave sub-agents out.
- **A model cannot start research.** Only the person does, from the composer, or by answering the card (P8-07), which the agent may also propose in the middle of a reply (P8-08). Follow-ups on a report are P8-09.
- **No suggestion off Auto** or with one step on the ladder: the kind question rides on the verdict (decision 0800).
- **The card is provisional on the agent mockups (P1-05).** Seen in a browser on November 28, 2026, on a throwaway server built from this branch on port 7983 with a data folder inside the worktree (removed afterwards), signed in as the test tenant on its recorded ladder: the card in place of the reply with the recorded plan, the budget, the time and why; Edit plan with a part removed, then the card as the task under way with one part, then its note and report; "Research this instead" below a reply, and its card. Just answer was not seen there: another lane's server on the same address took the sign-in cookie, so the call was refused as signed out. It is proven by the tests. Not seen in dark, or at phone width.
- **The question is not a message of the chat.** No turn is sent for it: the card and the note carry it, and a chat that held nothing else reads "Nothing has been said in this chat yet." above the card.
- **A model picked for the next message is not used.** A task runs on the model the chat would use by itself, as a background task does.
- **Files attached to the message are left out**, and the line above the composer says so.
- **Citations as links inside the panel.** The note's citations are links; the report in the artifact panel has its numbers as text and its sources as a linked list.
- **Two calls at once** can each pass a budget's check and together spend more than it by one call's cost, as at the cap.
- **Reading PDFs and pages built by script**, which `web_fetch` does not do yet.
- **The local machine's slots are provisional** on the owner's answer (P8-10). Not yet:
  - A part past the slots with no other step it may use is refused, not run over the limit; an owner question asks which (decision 0841).
  - Research off Auto, a turn going on after an approval and "Try a stronger model" are not counted (decision 0842).
  - The slots are each person's, not the machine's: two people's research can each hold their share of one machine.
  - The web's words for `local_busy` are in `web/app/src` (`autoWords.ts`, `AutoParts.tsx`); `web/dist` is rebuilt by the integrator.
  - No case in `verify`, and no run on a real local machine: that is P14-08's live check.
- **Follow-ups on a report are provisional** on the owner's answer (P8-09). Not yet:
  - An edit the person makes to the report while an extension works is not in the new version, which builds on the version the task read (decision 0932); the edit stays in the artifact's versions.
  - A report only grows: a follow-up that corrects an earlier section adds one that says so.
  - Off Auto, or with one step left, there is no verdict, so no extension is offered; the Research switch starts new research.
  - A chat with a report carries it in every call, up to `research.followup_report_chars`, even once it has moved on.
  - Not seen in a browser, and no case in `verify`.
