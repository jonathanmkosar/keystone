# 0841. Research past its slots takes the down machine's path, and never waits

November 28, 2026 · decided in P8-10 · provisional on the owner's answer on local slots

## The question

A research turn finds every one of the person's local slots taken. The spec says it goes to the next step of the ladder, as when the local machine is down, and never waits. What does the router do with it, what does the reply say, and what happens when no other step may take it?

## The decision

- **A new fact, `router.Facts.LocalBusy`**, set by the turn. The router reads it as it reads a down machine (rule 4): every local step is skipped, as `local_busy`; the verdict is not asked of a local decision model (rules only, `local_busy`, "Rules only: research is using its share of the local machine"); a decision model that is not local chooses among the steps left. The router still keeps no state and reads nothing itself.
- **A down machine says so first.** When the machine is down and the slots are taken, the step is skipped as `local_down` and the notice is `local_unavailable`: that is the truer reason.
- **The reply carries the notice `local_busy`**, kept on the turn's route and its verdict row like `local_unavailable`, and the turn inspector and the reply say it in words.
- **No other step may take it** (a held chat whose only steps it may use are local, or a ladder of local steps only): the turn ends at once with the code `local_busy`, which may be tried again, as a down machine ends it with `local_unavailable`. For a research part, the report says which part did not finish.
- **Nothing ever waits for a slot.** There is no queue.

## Why

- The spec asks for the down machine's behaviour, and the router already has it: one more fact and one more reason reuse every rule, the held chat's guard and the notice, with no new path through the router.
- A separate notice and code, rather than `local_unavailable`, because the machine is answering: telling the person it is not would be false, and a later message on the same machine would be wrongly skipped if it counted as down.
- A held chat is never moved to a hosted step by it: the fact only removes candidates, and fixed rule 3's checks run after it as before.

## What it costs

- A research part with nowhere else to go fails instead of waiting. With one slot, research whose ladder is only local runs one part at a time and loses the rest. An owner question asks whether such a part should run over the limit instead.
- A research turn past its slots is decided by the rules alone when the decision model is local, so it goes to the lowest step left rather than the one a verdict would pick.
