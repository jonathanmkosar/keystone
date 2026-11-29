# 0803. The turn reaches research through a hook the research runner gives when it is bound

November 28, 2026 · decided in P8-07

## The question

The turn decides that a card is shown, but the card's task is research's, and `internal/research` imports `internal/turn`, so `turn` cannot import `research`. Who asks whom, and who decides which turns may be offered research?

## The decision

- **`turn.ResearchOffers`**, an interface of two methods: `MayOffer(ctx, store, chatID, requestID)` and `Offer(ctx, store, turn.ResearchOffer)`, which returns the task's id. `research.Runner` has both.
- **`research.Runner.Bind` gives itself to the turn runner** (`turn.Runner.SetResearchOffers`), the first one given staying, as `Bind` already keeps the first turn runner. `internal/app` and every test rig that binds research get the card with no line of their own.
- **The turn asks the kind question** only when the hook is set, `research.suggest` is on, and the turn is the person's own new message: not a retry, not "Try a stronger model", not a turn resumed after an approval (its route is read back, not asked), and `MayOffer` says yes.
- **`MayOffer` says no** for a research task's own chat (`isWork`) and for any turn sent under an unattended run's request id: a sub-agent's, a background task's, a schedule's, a research task's own.
- **When `Offer` fails** (as many tasks open as the person may have, or anything else) the turn answers as usual and its verdict is marked `action`, so "Research this instead" is there, and says why when it is tried.

## Why

- **Research knows which chats are its own and which runs are unattended**; the turn knows the verdict and the message. Each decides what it knows.
- **Binding is the one place both runners meet** already, in `internal/app` and in every rig.

## What it costs

- A turn runner bound to no research runner (the turn package's own tests) never asks the kind question; the router's and the research package's tests prove it.
