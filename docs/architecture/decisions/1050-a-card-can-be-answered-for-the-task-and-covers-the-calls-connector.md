# 1050. A card can be answered for the task, and the answer covers the call's connector

December 19, 2026 · asked for by the owner

## The question

A connector's tools each ask once a chat has read outside content, and a connector's own results are outside content. An errand through a browser connector was a card for every click, every typed word and every page. The owner's word on the day he added one: the cards "seem to be redundant and overkill".

`allow_task` (decision [1043](1043-one-answer-covers-a-task-and-only-the-persons-own-answer-gives-it.md)) already lets one answer cover a task, but only when the model thinks to ask first. His local model did not.

## The decision

**A card Keystone draws for a call can be answered a third way: "For this task".** The call runs, and the answer is the person's leave, for `agents.task_leave_lasts` in that chat, for:

- every tool of the call's connector, when the tool is a connector's;
- the call's tool alone, when it is the server's own.

The card says which, in one sentence, before the answer.

**No card offers it for** a call that reaches other people, the asking for a leave itself, `get_location`, or an address the agent wrote itself after outside content (decision 1021). Under a leave, a call that reaches other people still asks and a tool set to `never` is still refused.

**The leave is the same row an answer to `allow_task` leaves.** The rule in `internal/tools/approval` did not change.

## Why

- It is the person's own answer on a card Keystone drew, which is all fixed rule 2 asks. Content the agent read cannot press the button.
- The tools a leave covers are read from Keystone's record of the connector, never from the model or from a page.
- The person meets the choice at the moment the cards start, without the model having to ask first.
- A connector is the unit a person thinks in: "let the browser work". Its tools are used together, and a leave for one of them would only move the cards to the next.

## What it costs

- Keystone knows a connector's tool by its name. It cannot tell a click that reads from a click that buys. Under such a leave the connector does whatever the agent asks of it, and a page that tricks the agent can steer it until the leave lapses. The card says "whatever it does". The leave is for one chat, and it lapses.
- A leave given on a card may cover more than the five tools `allow_task` takes from the model. The model's own asking keeps its limit.

## Weighed and not chosen

- **Setting the tools to Always.** It does not help: after outside content a changing tool asks whatever its policy.
- **Marking the connector's results as Keystone's own.** The chat would no longer count as having read outside content, for every tool and for good.
- **A standing leave for a connector, with no end.** It would be a setting that switches part of fixed rule 2 off.
