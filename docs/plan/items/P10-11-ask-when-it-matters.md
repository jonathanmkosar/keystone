# P10-11. The agent asks when a step fails twice

Status: provisional (the owner's live check: a step fails twice, and the agent asks him one plain question)
Lane: agents
Depends on: P7-01
Owner gate: The live check: in a chat of his own a step fails twice, and the agent asks him one plain question.
Built without the gate: Everything, proven with the fake model.
Scope: The owner's ask of November 29, 2026: "I'd rather you come back and say this doesn't make sense, I need to ask you a clarifying question because I tried it and it didn't work out." The agent asks a question in the chat when a step fails twice or it cannot tell what the person wants, from a paragraph of the standing instructions, `agents.ask_when_unsure_text`. The approval rule and the fixed rules check are unchanged.
Proof: The fake model's step fails twice and the turn ends with a question to the person, not an approval card.

See `docs/plan/PLAN.md` for the intent, and `docs/plan/PARALLEL.md` for lanes and gates.

## Plan

Branch `agents/p10-11-ask-when-it-matters`, from `reboot` at c538bed.

- **The question**: a paragraph `agents.ask_when_unsure_text` added to the standing instructions when a call offers tools. When a step fails twice, or the agent cannot tell what the person wants (which of two places, which dates), it stops and asks the person a plain question in the chat. It does not keep trying, and it does not show an approval card for something it is unsure of. The question ends the turn, and the person's answer goes on with the task.
- **Proof**: turn tests with the fake model.

## Result

Built as planned; `docs/architecture/tool-loop.md` ("What the agent is told") describes it, decision 0894 says why, and `docs/journal/2026-11-29-agents-024.md` has what was run.

- **The question**: `agents.ask_when_unsure_text`, added to the standing instructions of a call that offers tools. A question is a plain reply: the turn ends as done, and the person's answer is the next turn of the same chat.
- **Proof**: with the fake model, a step that fails twice ends the turn with a question and no card.
- **Provisional**: the owner's live check.
