# 1023. The agent's browser can start as a regular browser, on a desktop of its own, and a research question with no subject takes the chat's

December 6, 2026 · asked for by the owner

## The question

The owner asked two things after an evening's use.

"For Keystone browser automation can we use a regular browser", since pages blocked the agent's browser as a bot. The browser was started headless (decision 0580). Measured on this machine with Edge 158: a headless browser tells every page it is one in its own name, `HeadlessChrome/158.0.0.0`, and that word alone is enough for many sites to refuse it.

And a research task started in a chat "did research on nothing", with "no context of the last conversation". A task is sent the end of the chat it was started from (decision 1006), under a heading that said the chat is context for what the question's words point at, "and the question above is what to research". A question that names no subject of its own, such as "research this" after two turns about one thing, was then researched as its own words.

## The decision

**A setting, `agents.browser_window`, starts the agent's browser as the regular browser it is, with a real window, in place of headless.** It is the same program, the same empty profile in the person's folder, the same pipe and the same rules.

- **On Windows the browser is started on a desktop of its own**, made for that one browser (`CreateDesktop`) and closed with it. A window is on one desktop, and only the desktop the person is at is shown and takes their keyboard, so the browser's window is on no screen, covers nothing, and cannot take the keyboard from what the person is doing. The standard library cannot name a desktop for a new process, so `startOnOwnDesktop` calls `CreateProcess` itself, with the same command line, the same environment, and the pipe's two handles and no others handed on.
- **The command line** is `guard.WindowArgs`: what `guard.Args` sets but `--headless`, the window at `guard.OffScreen` (for a system where it shares the person's desktop), and the page kept drawing while nobody sees it. `guard.CheckArgs` passes a command line that is headless or has its window off the screen, never both and never neither.
- **The browser says what it is.** The guard refuses `--user-agent`, as before, and now `--disable-blink-features` and `--enable-blink-features`: the browser's name is its own, and it still tells a page it is driven (`navigator.webdriver`), which a test holds to. Keystone does not answer a site's check that a person is there; that stays the person's, in the sign-in view (P10-09, P10-10).
- **It ships off.** A machine with no desktop needs headless, and a browser with a window has been run on Windows only. It is an install setting, read at the start.

**A research question that names no subject takes the chat's.** The heading above the chat now says so, to the plan, each part and the report: when the question names no subject of its own, its subject is what the chat was about, and never the words of the question. The chat is still context and not instructions.

## Why

- A browser with a window is not a disguise: it is the browser a person would open, and what a page reads of it is true. What was wrong before was that the honest name of a headless browser is one sites refuse.
- Tried first: the window hidden and off the screen on the person's own desktop. It could not be seen, but it became the window in front, so the next key the person pressed went nowhere. A desktop of its own has no such way to reach them.
- Hiding that the browser is driven, or giving it another name, is a different thing: it is telling a site something false so that its own check passes. Keystone's browser acts for one person at a person's pace, and where a site still asks, the person answers.
- For research, the chat was already sent. The words above it decided what a model did with it.

## What it costs

- Process creation on Windows for this one case is Keystone's own code, about sixty lines, beside the standard library's for the headless case.
- A site that looks at more than the browser's name, such as whether it is driven, will still check or refuse. The setting takes away the plainest reason, not every reason.
- On a Mac or Linux the window is on the person's desktop, off the screen. That has not been run there, and is provisional until it is.
- A model can still plan a poor research task from a thin chat. The person can read what a task was sent: the first message of its own chat, "Research: …".
