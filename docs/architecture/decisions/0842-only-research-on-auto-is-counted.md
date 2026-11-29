# 0842. Only research on Auto is counted; live chat never is

November 28, 2026 · decided in P8-10 · provisional on the owner's answer on local slots

## The question

Which calls count against `research.local_slots`, and which are left alone?

## The decision

- **Counted:** a turn on Auto of a research task's own chat (its plan and its report) or of one of its parts' chats, routed by the router. Since P14-06 a research task and its parts start on Auto whenever Auto is offered, so this is every research turn when the person has a ladder.
- **Never counted, never read:** a live chat's turn. It takes no slot, reads no count, and is never moved or refused by research. Its local call competes with research only as two calls to one machine always do.
- **Not counted:**
  - Research off Auto: the person has no ladder, or `router.auto_default` was off when the task started. There is no next step to move to, and moving to the fallback chain would be a second router; it uses the model named, as before.
  - A research turn going on after an approval: its step was chosen before and cannot move, so it runs on that step without a slot.
  - "Try a stronger model", which the person asks for, on a research chat's reply.
  - At the monthly cap or a run's budget, the person's fallback chain may still answer from a local model ([unattended-auto.md](../unattended-auto.md), "Not here yet"): that call is the cap's, not the router's.
  - The decision calls of a research turn that holds a slot are inside its slot; one past its slots asks no local decision model.

## Why

- Only the router can send a turn to another step without waiting, and only a turn on Auto is routed. Counting a turn that cannot move would leave two choices the brief rules out: waiting, or a limit that is not one.
- The brief's aim is live chat never stuck behind research, so live chat is left exactly as it was.

## What it costs

- Research off Auto can take every slot of the local machine. A person with no ladder has only the model they picked, so there is nothing else for it to use.
- The few uncounted calls above can, for a moment, put research over its limit by one.
