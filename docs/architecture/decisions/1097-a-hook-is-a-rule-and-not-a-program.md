# 1097. A hook is a rule, and not a program

December 22, 2026 · agents lane, P26-02

## The question

A hook is the person's own check around a tool call. In other harnesses it is a script, and the plan had it run in the sandbox. The owner asked for hooks now, with no sandbox. What can one be?

## The decision

- **A hook is plain values:** which tool, by name or a pattern such as `gmail_*`; words it looks for; the hours it holds; and whether it stops the call or adds a note. Both of the owner's examples in the plan, no work mail after nine and a note at each use of a site, are such a rule. With no code there is nothing to contain.
- **Before a call it can stop it or add a note; after one it can add a note.** After, it looks at what came back too.
- **It never allows.** The package has no approval to give and imports nothing of the approval rule, which a test holds. A call the fixed rules refuse is refused first.
- **It is asked before a card and again as the call runs.** Nobody is asked about a call that would not run, and a card that waited into the hook's hours does not slip past it.
- **When the hooks cannot be read, the call does not run,** and the agent says so. A check that breaks must not let through what it was there to stop.
- **The hours are in the person's own time zone,** and may go past midnight.
- **The agent can write one** when asked, with `save_hook`, and it asks each time, for the reason `save_skill` does (decision 1096): a note is words that go into every chat.
- **They hold everywhere the person's turns run:** chats, background tasks, scheduled runs and sub-agents.

## Why not another way

- **Scripts.** They wait for phase 25. The table can take another kind beside these.
- **Letting a model judge a rule written in plain words.** A check should give the same answer twice.

## Known limits

- A hook matches words. "No mail to work" stops the address it names and not another address of the same person's. The approval rule and the review of a step are still what stand between a tricked agent and the outside.
