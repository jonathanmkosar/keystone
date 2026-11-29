# 0921. The step ends with the card, and Just answer goes on from the tool's answer

November 29, 2026 · decided in P8-08

## The question

"It shows the card in the chat and ends the agent's step there." A turn cannot wait for the card: the person may never answer, and the chat's queue would be held behind them (agents 021). What does the turn write, where does the card stand, and what does Just answer do when the card comes in the middle of a reply rather than in place of it?

## The decision

- **The step's calls are answered first, as any step's are**: other calls of the same step are decided, asked about and run as usual. Then the tool results are written, and the turn writes Keystone's short message, `turn.ProposedCardText`, as its reply, and ends with the stop reason `end`. The model is not called again in that turn.
- **The card stands in place of that message**, after the reply's steps and words: the screen draws the reply as it is, drops the card's message, and draws the card there. A screen that does not know the card reads the message.
- **The card is offered "in place of the reply"** (`card_offer = card`), with no verdict. So **Just answer is P8-07's**: a retry of the card's message, whose branch starts from the tool results. The model is called with the whole reply so far and propose_research's answer, which says: if they choose Just answer, answer from what you have and do not propose research again.
- **That turn proposes no more research.** A turn that is a retry of a proposed card's message (Just answer, or the person making the card's reply again) still offers the tool, since its history holds the call, but a call is answered "The person chose Just answer on the research card…" with no card.
- **One card a step.** A second `propose_research` call in the same step is answered "already proposed" with no second card. The same call answered again after a restart is given the same card (`research_proposals` is keyed by turn and call).
- **When no card can be made** (as many tasks under way as the person may have, or anything else), the call is answered with why, and the turn goes on: the model answers from what it has.

## Why

- **The card replaces only what it stands for.** Unlike P8-07's card, which stands for the whole reply, a proposal comes after work the person should still see: the searches, the words before the call.
- **Reusing P8-07's answer path** keeps one Just answer, one route, one screen; the retry already makes a branch beside the card, which is exactly "go on without research".
- **A Just answer that proposes again** would loop between the card and the model; refusing it in that turn is the narrowest guard, and leaving the tool offered keeps the history valid for providers that require a tool call's tool to be defined.

## What it costs

- "Try again" on a proposed card's reply goes on without research too. A person who wants the card again sends the message again.
- The tool's step is shown above the card with the agent's question; the card shows it again, as research would take it.
