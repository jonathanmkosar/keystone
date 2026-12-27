# 1101: The Scheduled screen has the iPhone app's cards

December 27, 2026. Amends 1013, on the chosen task and the form. The list, the pause and its toast are as 1013 says.

## The question

The owner asked for the iPhone app's scheduled task screens to follow another assistant's, and then for the website to get all the app's updates. What does the website take?

## The choice

**A task's page and its form have the app's cards, words and rules** (`web/app/src/Scheduled.tsx`, `ScheduleForm.tsx`, `schedules.ts`).

- The page: the name with Edit, Delete and Run now; Instructions, cut with Show more when long; Details with Active, Next run, Repeats and Permission, and Model, Budget and Incognito only when the task has its own; History, five runs and then View all, each run a line that opens its chat.
- The form: Name, Instructions, a card with Model and Permission, a Schedule card that says in words what is chosen, and More options. Create or Save waits for a name, instructions and, for a task being changed, a change.
- Times are said on the browser's own 12 or 24 hour clock. They are still read from the text the server sent and never moved to the browser's zone.
- Permission says "Your approvals" and leads there: Keystone keeps no permission for one task.

## What it costs

- The table of runs is gone, and with it the count of steps. The run's chat has them.
- The missed-run rule and the budget's fallback are behind an i, or in Settings, and no longer on the page.
