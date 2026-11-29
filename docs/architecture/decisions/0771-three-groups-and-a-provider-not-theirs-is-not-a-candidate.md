# 0771. Three groups, each ordered by the strategy, and a provider that is not theirs is no candidate at all

November 28, 2026 · decided in P7-09

## The question

The candidates for a search are the person's own ready providers, then the admin's for that person, then the general ones not switched off for them (`SPEC-web-search.md`, "Choosing a provider"). The admin keeps one order across all of their providers. How do the admin's order and `web.strategy` meet the groups, and what does a search do with a provider that is someone else's, or switched off for this person?

## The decision

- **Three groups, in that order, each ordered by `web.strategy`** within itself, as decision 0682 ordered two. The admin's order is kept inside each group: a general provider placed before a provider for this person still comes after it. `web.max_attempts` counts across all three, and a soft test search still goes first, alone (decision 0686).
- **A provider for another person, and a general provider switched off for this one, are not candidates.** They are left out before anything else is read: no key read, no state settled, never a soft test from this person's search, not counted as set up (so a person with nothing of their own is told search is not set up, though the admin has providers for others), and never named in a line of the result. A provider that is theirs but disabled, without a key, or out of the rotation is named as before.
- **The test is plain data**: `groupFor` takes the provider's `for`, the person's id and their `web.general_off`, and returns 0, 1, 2 or not theirs. The same function picks what `web.Offered` shows a person, so what a search may use and what a person is shown cannot drift apart.

## Why

- **The spec's order is about whose provider it is**, not the admin's list. The admin sets a provider for one person to give them something more, and it should be used before what everyone shares.
- **Naming another's provider would tell one person what the admin set for another.** Leaving it out entirely, rather than as "not for you", says nothing.

## What it costs

- A person cannot see that the admin has providers for others, even in an error. That is the point.
