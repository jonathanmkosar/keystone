# P6-12. Memory's switches on the Memory screen

Status: provisional
Lane: interface + knowledge
Depends on: P6-09
Owner gate: The owner's look at the screen.
Built without the gate: Everything, on the invented test person.
Scope: The Memory screen shows the person's on-and-off memory settings as switches, flipped where they are, with a row to the rest in Settings.
Proof: The three switches are settings the registry has, on-or-off and the person's own; a switch that would not work is left out; a flipped switch is still flipped after the screen is opened again.

See `docs/plan/PLAN.md` for the design this item delivers, and `docs/plan/PARALLEL.md` for lanes and gates.

## Why now

The owner's reference of December 18, 2026 has switches for memory beside the pages. Keystone's were three screens away, in Settings.

## Built, December 19, 2026 (knowledge 016, decision 1036)

1. `memorySwitches` in `web/app/src/memoryPages.ts`: which settings are shown, in what order, and which are left out.
2. "How memory works" in `web/app/src/Memory.tsx`: Recall, Remember from chats, Chat recaps, and **More memory settings**.
3. No route, no setting and no Go code is new.

## Seen

On a scratch install with the invented test person, at a phone's size in the dark theme and a desk's in the light one: the three switches, Chat recaps turned off, and still off after the screen was opened again.

## What is left

- **Provisional on the owner:** his look.
- The iPhone app has no such switches.
