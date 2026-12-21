# 1080. Quiet hours hold one notice for each chat until they end

December 20, 2026 · core lane, P22-04

## The question

The item says no notice goes in `notify.quiet_hours`, except a waiting card if `notify.cards_in_quiet` says so, and its built answer to the owner's question says replies and jobs "wait until morning". Are they dropped, or sent later?

## The decision

Sent later, once:

- A reply or a task's result in quiet hours writes one row for its chat in `notify_held` (the last kind wins), and arms one timer for the person at the hours' end.
- At the end, each held chat sends one notice by the rules as they stand then: open screens, `notify.gap`, the title rule. A chat that was opened in the meantime still sends one; the notice opens it.
- A waiting card goes at once when `notify.cards_in_quiet` is on, as shipped, because the work waits on the answer.
- The timer is in memory. A restart keeps the rows, not the timer: they go with the person's next event outside quiet hours. No loop over every person is started for it.

Quiet hours are read in the person's `agents.time_zone`, else the machine's. A value that does not read as two times of day is taken as no quiet hours, and the server's log says so.

## What it costs

- After a restart in the night, the held notices wait for the next event, which may be hours. The chats hold everything; nothing is lost but the nudge.
- A morning with many finished tasks sends one notice for each chat, which `apns-collapse-id` and the phone's grouping keep tidy.

## What would change it

The brief's notices (P22-09), which may gather the night's work into one.
