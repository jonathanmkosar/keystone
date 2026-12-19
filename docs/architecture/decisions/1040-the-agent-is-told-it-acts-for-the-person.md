# 1040. The agent is told it acts for the person

December 19, 2026 · decided in P10-22

## The question

The owner asked his agent, in a chat, to get his key for a search service and set search up. The agent would not, told him why he should not want it, and gave him steps to do by hand. He wrote: "The whole idea of this was to have a system which we can do this type of interaction. Can we design such that the agent is not bothering me and just does what I say".

The chat's debug file shows two causes, neither of them an approval card:

1. Web search had no key, and its error named a secret, not a screen.
2. The model refused and lectured on its own. Nothing in the call said that it acts for the person.

What should a call tell the model, and what stays as it is?

## The decision

**A paragraph in the standing instructions of a call that offers tools, a setting the person can reword** (`agents.act_for_me_text`): the agent acts for the person. When they ask for something a tool can do, it does it and says in a line what it did. When it cannot, it says in one line what is missing and the one step that would fix it.

**The search error names the screen.**

**No rule changes here.** What asks first still asks. Fewer cards for a task the person gave is a separate question, put to the owner in `STATE.md` with a recommendation (P10-23).

## Why

- The model can only use what a call tells it about. Nothing told it whose system it was in.
- A model's habit of refusing and advising is right for a stranger's chat and wrong here, in a person's own system set up to act for them. Saying so in the call is the only place to correct it.
- Words in a setting can be reworded by the person when a model reads them badly, with no release.
- Changing what asks is a change to how fixed rule 2 is kept. That is the owner's to decide with the trade in front of him, not something to slip in with a wording fix.

## What it costs

- **One more paragraph in every call that offers tools.** On the owner's local model that is free; on a hosted one it is a small cost each call.
- **Words do not bind a model.** One may still refuse. The paragraph makes the right answer the stated one, and the owner can sharpen it.
- **The agent cannot yet finish the errand he asked for.** It can read the key, but no tool saves a search key. P10-23 lists that.
