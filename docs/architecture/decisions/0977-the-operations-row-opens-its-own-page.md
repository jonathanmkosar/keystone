# 0977. The Operations row opens its own page

November 29, 2026 · decided in P10-16

## The question

The spec puts Operations in the Activity group, and a row opens its screen with a back arrow. Operations is not a settings screen: since P11-03 it is the page `/operations`, wider than the settings column, and `/settings/operations` sends there. Should the row open it inside Settings?

## The decision

- **The row goes to `/operations`**, the page of its own, as the old tab did. It wears a chevron like every other row. `/settings/operations` still sends there.
- It has no back arrow to Settings; the sidebar and the browser's back reach Settings again.

## Why

- Operations was laid out in P11-03 for the full width of the page ([operations.md](../operations.md)); squeezed beside the home it would lose most of it.
- One page at one address, rather than the same component in two frames.

## What it costs

- One row of the home behaves differently from the others: it leaves Settings. If the owner wants it inside, the route can render `Operations` in the screen column instead of sending; the row needs no change.
