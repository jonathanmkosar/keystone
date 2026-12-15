# 0998. Auto routes again before the fallback chain answers for a local step

December 2, 2026 · decided after the P14-08 live check

## The question

Decision 0693 routes a message on Auto again when its first call fails with `unavailable` on a local model, and left a fallback chain (`routing.fallback_models`) to answer as it always had. The owner's live check found what that costs: with a hosted model in his fallback chain, the first message after his Mac mini went down was answered by the chain, so its call did not fail and it was never routed again. The reply came from Haiku with no notice, and the turn's `route` and `end` events named the local model. Which of the two answers that message?

## The decision

- **The reroute does.** While the first call of a turn on Auto is being made on a route the router chose this run (not routed again yet, not a stronger model), the chain's `Moved` hook stops the chain at a local link that failed with `unavailable` and returns that failure. The call ends on the local model, the runner records it once, as any failed call, and `reroute` routes the message again: local steps skipped, a second route event with the notice `local_unavailable`, and a held chat with no other step fails with `local_unavailable`, which may be retried.
- **The turn's model is the new step's.** After a reroute the turn's `model` column, and so its `end` event and its route, name the model that answers.
- **Everywhere else the chain is unchanged.** Tool steps after the first, a turn already routed again, a stronger model, a model picked by name, titles, summaries and the memory pass still fall back as before, and a refused call (the cap) is not handed to the reroute.
- The state is a small struct the turn's copies share (`row.handoff`), set around the first call, because the chain is built before the turn's route is kept.

## Why

- The spec's proof asks that with the local machine off the next step answers with the notice. With the chain answering, the person was not told the reply came from a hosted model, and the record named the wrong model.
- The router picks the next step by the ladder and the verdict, so the reroute's answer is the step the message would have got had the machine been known down. The chain's first fallback is the same for every message.

## What it costs

- A local step whose chain held another local model (a second local machine) no longer reaches it on Auto's first call: the reroute skips every local step while the machine is noted down. Keystone's owner has one local machine.
- A reroute asks the router again; with the decision model local and down, the rules alone choose, so it is no slower than the chain.

Changes decision [0693](0693-a-local-step-that-does-not-answer-is-routed-again-once-before-anything-is-passed-on.md), its fourth point.
