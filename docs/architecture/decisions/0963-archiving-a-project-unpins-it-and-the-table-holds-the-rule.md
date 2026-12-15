# 0963. Archiving a project unpins it, a pin of an archived one is refused, and the table holds the rule

November 29, 2026 · decided in P10-13

## The question

The contract says an archived project cannot be pinned (400 with a sentence) and archiving a project unpins it. Where is that held, and what of a change that archives and pins at once, or brings back and pins at once?

## The decision

- **`projects.Update` holds it.** Archiving sets `pinned = 0` in the same statement. A pin asks in the `UPDATE`'s own `WHERE` that `archived_at IS NULL`; when no row is changed and the project is there, the pin is refused with `ErrInvalid`: "an archived project cannot be pinned; bring it back from the archive first". The route gives that as 400.
- **One change, read as its end state.** `{"archived": true, "pinned": true}` is refused: it would end archived and pinned. `{"archived": false, "pinned": true}` is taken: it ends brought back and pinned. Unpinning an archived project is taken; it changes nothing.
- **Bringing a project back does not pin it again.** The pin it had is gone with the archive.
- **The table holds it too.** The migration gives `projects.pinned` the check `pinned = 0 OR archived_at IS NULL`, so no later write, from any package or by hand, can leave an archived project pinned.
- **`POST /projects` refuses `pinned`**, as it refuses `archived`: a project is made, then pinned.

## Why

- A check in the `WHERE` cannot be raced: an archive that lands between a read and the pin makes the pin change nothing, and the pin is refused, rather than pinning an archived project.
- The table's check is the fixed form of the rule. A refusal in Go gives the sentence; the check makes sure the sentence is never the only guard.
- Reading a change by its end state is what a person means by sending both fields together.

## What it costs

- Two places say the same rule. The test holds both: a pin of an archived project is refused by `Update`, and a raw write that archives a pinned project is refused by the table.
- A person who archives and brings back a project pins it again by hand.
