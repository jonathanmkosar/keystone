# 1109: Work for every person goes through one walk

December 30, 2026.

## The question

Twelve loops over people were each written by hand, and the brief brings several more. How is each kept from forgetting something?

## The choice

**`tenant.Install.Each` walks the people.** It opens one person's store at a time and closes it before the next. A person whose store does not open, or whose work fails or panics, is in the log, and the walk goes on.

**Whoever writes a walk says whether a pause holds it.** `Walk.Held` has no default: it is `unattended.Paused`, or `NeverHeld` for work that acts in nobody's name. A switch that cannot be read counts as held.

**`verify` counts the loops that were there before**, in `tools/verify/walks.go`, each with its reason. One more fails the check, and so does a line that is no longer true, so the list can only get shorter. It is in the quick gate.

## What was left

The loops that work are not rewritten for its own sake. Money's was, as the first to use it.
