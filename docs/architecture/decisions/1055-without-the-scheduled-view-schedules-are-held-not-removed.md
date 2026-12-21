# 1055. Without the scheduled view a person's schedules are held, and nothing is made up

December 20, 2026 · decided in P15-04 · provisional on answer A3, assumed · touches the agents lane's `internal/schedules`

## The question

The item says a schedule whose view is turned off is held, not deleted. A schedule runs with no call to any route, so the door cannot hold it.

## The decision

**`schedules.Options.Hold` is asked for each person as the scheduler looks for due schedules, after their own two switches. `internal/app` answers from `views.Gate.HoldSchedules`.**

- The schedules are kept as they are, enabled or paused.
- None starts a run while the view is off.
- A due time that passes is moved on and not made up when the view returns, exactly as with the person's own pause switch: the code path is the same one.
- If the views cannot be read, the schedules are held.
- The wiki upkeep jobs run as schedules of the same scheduler and are held with them.

## Why

- **One more reason beside two that exist.** `heldAll` already answers for the person's pause switch and the switch that pauses every agent. A third answer through the same function inherits "nothing is made up" and its tests.
- **A function, so `internal/schedules` learns nothing of views.**
- **Not deleted**: the admin may give the view back, or may have taken it away by mistake.

## What it costs

- **One existing line of `internal/schedules/unattended.go` changed.**
- **A schedule's `held` flag in the API does not say why**, and is not set for this reason. The person cannot read it while the view is off, and when the view returns the hold is over.
- **A run that had already started is not stopped.**
