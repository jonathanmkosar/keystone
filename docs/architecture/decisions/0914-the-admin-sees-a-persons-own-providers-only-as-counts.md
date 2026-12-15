# 0914. The admin sees a person's own providers only as counts, read through the view

November 29, 2026 · decided in P7-08

## The question

The admin's Operations shows "search use for each person by provider", and the spec says "a person's own providers show there only as counts, never by key". A person's own providers and their counts are in the person's database. How does the admin read them, and how much?

## The decision

`GET /api/v1/admin/web-search/use` returns, for each person: how many providers of their own they have, and their searches and cost of those this month all together (`web.OwnCounts`); and their searches of each of the admin's providers (from `data/admin/search.db`). No own provider's name, kind, address, key name or state.

The own counts are read through the admin view's `with`, so each person's log has the admin's read, before and after, with `"read":["search_counts"]`, as the People list's reads are. The Install tab reads it when it opens, never on a timer, as STATE settled for People.

## Why

- **Numbers only** (A2): a count says how much a person searches, not what or where.
- **The person can see it**, in Settings → Admin access, as every admin read of theirs.

## What it costs

- Each opening of the Install tab writes two entries in every person's log.
