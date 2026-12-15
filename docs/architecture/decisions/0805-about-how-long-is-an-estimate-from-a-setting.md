# 0805. "About how long" is an estimate from a setting

November 28, 2026 · decided in P8-07

## The question

The card says about how long the research will take. Keystone has never timed a research task. What does it say?

## The decision

- **A new install setting, `research.minutes_per_part`**, 3 as shipped. The estimate is the plan's parts in rounds of `agents.subagents_at_once`, and one round more for the report, each that many minutes: two parts, three at once, is about 6 minutes. While the plan is made, the task's most parts stand in for them.
- It is read when the card is shown, so a change holds at once, and it limits nothing: it is words for the person.

## Why

- A number in code would be a value someone will change once real research has run, which is what a setting is for.
- Rounds follow how parts actually run: `agents.subagents_at_once` of them at a time.

## What it costs

- Until research has run on the owner's models the number is a guess. The journal (agents 021) asks for it to be looked at after a real task, with the budget.
