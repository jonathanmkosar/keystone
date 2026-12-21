# 1085. The Approvals screen can be searched, and Allow all sets every tool to Always

December 20, 2026 · agents lane, P7-02

## The question

After decision 1083 the owner said: "the approval is all confusing. I want it organized and searchable and have button that sets them all to allow."

## The decision

- **Allow all**, at the top of the screen, sets every tool to Always. It takes one more press to confirm, which says how many tools it sets and what still asks. Each tool is set through the route that sets one, so each is its own change in the audit log, and the rule (`approval.Decide`) reads nothing new.
- **What it passes over.** `allow_task` and `propose_research` may not be Always (`storePolicy` refuses them, decisions 0420-era and P8-08). `GET /tools` now says so for each with `no_always`, and Allow all and a group's Always skip them, so neither is refused halfway through.
- **Keystone's own tools are a group too.** They get the same "All its tools" control, counts and fold as a connector, first on the screen.
- **Each group says its counts**, such as "12 always · 3 ask".
- **A search field** finds tools by any word of their name, their words on the screen, their description or their connector, and opens the groups that hold them.

## What still asks after Allow all

The same as decision 1083: sending to or telling other people; once a chat has read outside content, a step Keystone's review cannot tie to what the person asked; and a web address the agent wrote itself.

## What it costs

A new tool a connector lists later starts at its default, as before. Allow all can be pressed again.
