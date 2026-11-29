# 0912. An order takes the places the named providers held

November 29, 2026 · decided in P7-08

## The question

The admin's providers, general and for each person, are one list in `data/admin/search.db`, with one position each. The admin orders the general ones on one screen and one person's on another. `Providers.Order` (P7-06) takes the whole list. How does a screen order one group without moving the others?

## The decision

`OrderEntries(names)` takes any subset of the set's providers, each once. The providers named take the places those providers held, in the order given; every other provider keeps its place. A list of every provider is a plain order, so a person's routes, which hold one group, use the same function. A name not in the set, or named twice, is refused as `ErrBad`; an empty list changes nothing.

The screens move one provider up or down within its group and send that group's names.

## Why

- The search tries groups in a fixed order (own, the admin's for the person, the general ones; decision 0771), and orders within each group by position. Moving within a group is all a screen needs, and the slots keep every other group's order as it was.
- No second position column, and no change to how a search reads the order.

## What it costs

- Positions are shared across groups, so the numbers in the database interleave. Nothing reads them but the order.
