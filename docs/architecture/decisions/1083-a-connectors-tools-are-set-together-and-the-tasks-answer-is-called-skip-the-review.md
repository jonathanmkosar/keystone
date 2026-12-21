# 1083. A connector's tools are set together, and the card's task answer is called "Skip the review"

December 20, 2026 · agents lane, P7-02 and P10-30

## The question

The owner asked what "For this task" on a card means, and said: "We should approve at connector level for each tool so we don't have aprove again in taks or chats or scheduled runs or anything else."

Two things stood in the way. The Approvals screen listed every tool by itself, so setting a connector to Always ahead of time meant one select per tool. And "For this task" did not say what it did: by then the card's tools were already on Always, and the answer let them run without Keystone's review of each step, in that chat, for `agents.task_leave_lasts`.

## The decision

- **The Approvals screen groups the tools by connector.** Keystone's own tools come first, under "Keystone's own tools". Each connector follows, by its label, with one select, "All its tools", that sets every tool the connector last listed to Always, Ask or Never. The tools stay under it in a fold, each with its own select, so one may still differ. When they differ the group's select reads "Some of each".
- **The server says which connector a tool belongs to.** `GET /api/v1/tools` gives each connector tool `connector`, its connector's label, from Keystone's own record of what the connector listed (the same `Family` the card's Always reads). Nothing a model or a tool's result said is read.
- **There is no new kind of policy.** Setting a group sets each tool through the route that sets one, one at a time, so each is its own change in the audit log, and `approval.Decide` and fixed rule 2's guard read exactly what they read before. A tool the connector lists later starts at its default; the screen says so.
- **The same policy holds everywhere.** Chats, background tasks and scheduled runs are all turns on the same runner, and each reads the person's policies the same way. The screen now says "in every chat, task and scheduled run".
- **The card's task answer is called "Skip the review".** Its sentence: "Skip the review: every tool of Harbour runs without asking in this chat for the next 30 minutes, whatever it does. Anything that reaches other people still asks." A step it covers wears "approved, review skipped". The route (`approve-task`), the setting and the rule are unchanged.

## What still asks, whatever is set

As before, and said on the screen: a call that reaches other people; once a chat has read outside content, a changing step Keystone's review cannot tie to what the person asked (or every changing step, with `agents.step_review` set to ask); and a web address the agent wrote itself.

## What it costs

- A connector that lists a new tool does not put it on Always by itself. A policy for a whole connector, read by the rule, would cover that, and would be a change to the rule's input; it waits for the owner to ask for it.
- The iPhone app's card and its settings follow in its own repo.
