# 0997. Auto asks the measured tier question, on the message's text alone

December 1, 2026 · decided in P14-09

## The question

The owner measured a question on his decision model, `d3:4b` on his Mac mini: a score over four tiers of model, asked of the task's text alone. On 120 tasks it gave the exact tier 85% of the time and never kept a task that needed a cloud model local, with a rule that turns the answer into a tier (tier 0 when it is the most probable, otherwise the first tier whose running sum reaches 0.7). The router asked an untested question instead: a choice among the ladder's candidates, shown the message with a block of facts. How does Auto ask the measured question, and what does it do with the parts the measurement did not cover?

## The decision

- **A `score` question on the seam**, as Ollama has it: levels numbered from 0, each described, answered with a probability for each level and a score. The router's tier question is one; `choice` and `yes_no` are unchanged.
- **`router.verdict_question`, `tiers` by default, `steps` kept.** `steps` is P14-03's question, unchanged, so the change can be undone with one setting if the owner's live check disagrees with his measurement.
- **The state is the text alone.** The measurement sent only the task's text. The facts block (tokens, images, files, tools, the previous step, the turns) would be new words in the state that the measured accuracy says nothing about, and what it tells is already used elsewhere: the rules take the facts into account before the verdict (an image, a size, a held chat narrow the candidates), and a tier whose step is left out moves up. So the facts are not sent, and there is no setting to send them: a setting would invite an unmeasured state.
- **The wording is settings, with the measured words as defaults**, and each description says that changing them leaves the measurement behind. The number of tiers is not a setting: four is the shape of the measured question, and `router.tier_steps` names a step for each.
- **The measured rule replaces `router.min_confidence` in `tiers` mode.** The quantile is a setting, `router.tier_quantile`, 0.7. A sum within a billionth under the quantile reaches it, since 0.2 + 0.5 is a hair under 0.7 in floating point and is meant to reach it.
- **A tier goes to a step**, by `router.tier_steps` or, empty, spread over the ladder as round(i×(n−1)/3). A tier whose step is not a candidate goes to the next candidate above, as moving up already works (decision 0673), and to the highest candidate when there is none above. In `steps` mode a verdict naming a step that was no candidate was the rules alone; in `tiers` mode the answer never names a step, so moving is the only reading that uses it. A held chat sure of a hosted tier therefore gets its highest local or trusted step, never a hosted one.
- **The record keeps its shape.** `StepAnswered` is the most probable tier's candidate, `Probability` that tier's probability, and `MovedUp` says the rule climbed past it. The tier itself is in the reason line (`tier 3`), not in a new column of `router_verdicts`, so this item needs no migration.
- **Tier steps not on the ladder are refused by `Settings.Check`**, as is a higher tier on a lower step. With an empty ladder there is no Auto and they are not held to it. The refusal is when the router is used, not when the setting is written, as for every router setting: the registry has no check across settings.
- **The cut.** In `tiers` mode a text longer than `router.verdict_head_chars` (2800) and `router.verdict_tail_chars` (1200) together is its first and last characters, counted as runes, joined by the line `[...]`. Measured: the same accuracy, and the slowest decision from 15 s to 1.2 s. `steps` mode keeps `router.verdict_max_chars`.

## Why not the others

- **Keep the facts in the state.** They might help the decision model, but nothing measured says so, and the measurement says the text alone is good enough. If the owner wants them back, a later measurement decides it, not a guess here.
- **Rules alone when the tier's step is no candidate**, as `steps` mode does for a step that is no candidate. That throws away an answer that is still right about how hard the task is; the brief asks for the move.
- **The tier in a column of `router_verdicts`.** Useful for the inspector, but a migration in the chats lane's table for a number the reason line already shows. Left for when the inspector asks for it.

## What it costs

- Changing the wording is now easy and silently unmeasured; the descriptions say so, and nothing more can.
- An admin who takes a step off the ladder while `router.tier_steps` still names it makes Auto refuse every message with a settings error until the tier steps are fixed or emptied.
