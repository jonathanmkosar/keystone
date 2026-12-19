# 1040. The agent is told it acts for the person, and how its browser stands

December 19, 2026 · decided in P10-22

## The question

The owner asked his agent, in a chat, to sign in to a search service and get a key. He offered the user name and the password. The agent said it had no browser automation, told him not to share a password, and gave him steps to do by hand. He wrote: "The whole idea of this was to have a system which we can do this type of interaction. Can we design such that the agent is not bothering me and just does what I say".

The chat's debug file shows three causes, none of them an approval card:

1. Web search had no key, and its error named a secret, not a screen.
2. Browser use was off for him, so the call offered no browser tool, and nothing said one existed.
3. The model refused and lectured on its own. The sign-in card, which types a password the model never sees, was built in P10-10 and was never mentioned to it.

What should a call tell the model, and what stays as it is?

## The decision

**Three paragraphs in the standing instructions of a call that offers tools, each a setting the person can reword:** that the agent acts for the person; how a sign-in goes while the browser is on; which switch turns the browser on while it is off.

**The search error names the screen,** and says to search with the browser meanwhile.

**Browser use stays off as shipped** (decision 0585). The owner turns it on for himself, once.

**No rule changes here.** What asks first still asks. Fewer cards for a task the person gave is a separate question, put to the owner in `STATE.md` with a recommendation (P10-23).

## Why

- The model can only use what a call tells it about. A tool that is switched off is invisible to it, so it said, truthfully as far as it knew, that it had none.
- A local model's habit of refusing passwords is right for a chat and wrong here, where a card exists for the purpose. Saying so in the call is the only place to correct it.
- Words in a setting can be reworded by the person when a model reads them badly, with no release.
- Changing what asks is a change to how fixed rule 2 is kept. That is the owner's to decide with the trade in front of him, not something to slip in with a wording fix.

## What it costs

- **About 230 more words in every call that offers tools.** On the owner's local model that is free; on a hosted one it is a small cost each call.
- **Words do not bind a model.** One may still refuse. The paragraphs make the right answer the stated one, and the owner can sharpen them.
- **The agent cannot yet finish the errand he asked for.** It can sign in and read the key, but no tool saves a search key. P10-23 lists that.
