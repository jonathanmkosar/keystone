# 1013. The Scheduled screen is drawn to the canvas

December 3, 2026 · decided in the interface lane, from the owner's canvas boards Scheduled and ScheduledStates

## The question

The Scheduled screen still followed the first round's draft, `design/screens/Scheduled.html`: Wiki upkeep was a section always open, with a card for each job and the Waymarks token box always showing; a failed run was only a red pill in the table; Pause all held every schedule with no way back but its own button. The owner's canvas draws the screen again. How much of it does the app take, and what does it do where the canvas is silent?

## The decision

**The canvas's screen, in the tokens, keeping what the app needs that the canvas leaves out.**

- **The header.** "Scheduled" with a 3 pixel double copper rule under it, **Pause scheduled runs** (**Resume scheduled runs** while held) and **New scheduled task**. Every label on the screen is in sentence case; the facts are "Schedule", "Model", "Budget", "If a run is missed". Times are on the 24-hour clock with no leading zero and the whole weekday.
- **A failed run.** Under the chosen task's head, as the canvas draws it: "Today's run failed." and why, with **Run it again**. It says "Google needs you to sign in again." and offers **Reconnect Google** only when the server says Google's sign-in is gone (the same `needs_you` button the new chat screen is given) and the run's reason is empty or names Google. For every other task whose latest run failed, a banner at the top of the screen names it and says the same, with **Run again** and **Show it**.
- **Pausing.** Pause scheduled runs shows the canvas's toast, "Scheduled runs are paused. Nothing is lost.", with **Undo**, which resumes them. Turning one task off by its switch shows the same toast with its name, and Undo turns it on again. The toast stays for the setting `interface.scheduled_pause_toast`, 8 seconds by default; then a quiet line says runs are paused, with **Resume scheduled runs**, for as long as they are.
- **Wiki upkeep.** One folded row, closed when the screen opens: how many jobs, and how many cannot run. Open, a row for each job (its name, its schedule, and either why it cannot run or its switch), and **Details** on each row with everything the old card showed, Run now among it. The one-step Waymarks setup (P8-11, decision 1009) is unchanged but sits behind **Connect Waymarks**, shown while jobs wait only on a Waymarks token.

## Why

- **The canvas is the owner's latest word on the look.** Where it draws something, the app draws it.
- **A banner for the tasks not chosen.** The canvas shows one task, and its strip says nothing about the others. A failure on a task that is not chosen would otherwise be one small pill in the list. The banner uses the strip's own words and rule, so the two never disagree.
- **Undo for one task too.** The switch pauses a task at a touch, so it gets the same way back as Pause scheduled runs.
- **The toast's time is a setting.** How long a notice stays is a value someone might change. 0 shows the line at once, for anyone who would rather not have a toast.
- **Nothing the cards showed is lost.** The fold and Details hide it; they do not drop it. A job that cannot run keeps its switch in Details, so one left on can still be turned off.

## What it costs

- Wiki upkeep's state takes a press to see in full, and a job's last run two.
- The list of tasks, the bar that pauses every agent and the line about the time zone stay, though the canvas does not draw them.
- The canvas's "$0.04 is usual" under the budget is not drawn: the server gives no usual cost.
- It was built with no browser to hand and is proved by the tests and the build only.

## What would change it

A canvas board for the list of tasks or for a phone, or the server keeping a usual cost for each task.
