# 0855. Scheduled runs and background tasks read signed-in sites while their switch is on

November 28, 2026 · decided in P10-09

## The question

May a scheduled run or a background task use the person's signed-in sites, and how does the browser know a call is one of theirs?

## The decision

- **Yes for reading, while `agents.browser_sites_unattended` is on** (a person's setting, on as shipped: the brief's recommended answer, provisional). Their clicks and typing on a signed-in site ask as every such call does (decision 0853), so they wait for the person's answer in the run's own chat, as any unattended side effect does (P8-01).
- **A call is unattended when its chat is a task's work chat**: a row of `jobs` with that `work_chat_id`. A scheduled run is a task in a chat of its own (P8-03), so it is covered the same way. A chat whose kind cannot be read gets no sign-in.
- **With the switch off, the site is not signed in for it**: the person's browser is started without the kept cookies (`modePlain`). A browser started the other way is closed and started anew when a call of the other kind comes, so one chat never borrows another's mode. A browser started without the sign-ins keeps nothing.

## Why

- The owner's first use, his league's news, is reading on a schedule; a roster change is a click, which asks wherever it comes from.
- The work chat is the one thing every unattended call has, and the task's table already says it.

## What it costs

- A person who has a task reading a site while they browse in a chat with the switch off starts the browser again at each change of kind, a second or so each time.
