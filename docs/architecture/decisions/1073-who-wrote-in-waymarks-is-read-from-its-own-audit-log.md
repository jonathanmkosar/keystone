# 1073. Who wrote in Waymarks is read from its own audit log

December 20, 2026 · decided in the knowledge lane, building P12-01

## The question

The cutover is done when only Keystone's own agents write in the owner's Waymarks for him, and the older Keystone's wiki writes are off. The item's proof is Waymarks' audit. How is that shown, and not asserted?

## The decision

**`tenant waymarks writers <tenant-id> [since]` reads Waymarks' own audit log and names every principal that wrote.** The code is `internal/wikijobs/writers.go`.

- **It reads Waymarks, not Keystone.** Keystone's log knows only what Keystone did. Waymarks records every call and every change, and its database refuses to alter an entry.
- **An administrator's token, from standard input, not kept.** Only an administrator may read the log. The command makes three kinds of read and writes nothing.
- **Every action not known to be harmless is a write.** Calls, reads, batches, sign-ins and an administrator's work are left out by name. Anything else counts, an action this version has never heard of included.
- **Keystone's agents are held to their own work.** The intake adds sources, the embedder pushes vectors, and each job does what its grant is for. A page written by the reader is reported though it is Keystone's agent.
- **Anybody else makes the answer no**, people too. Waymarks cannot tell a person's hand from an old program using that person's token, so the owner is shown the name and the time and judges. `core`, Waymarks' own name for itself, is listed and not counted.
- **No write at all is not a yes.** The exit status is 0 only when Keystone's agents wrote and nobody else did.

## What was set aside

- **A list of the actions that are writes.** One added to Waymarks later would be missed, in the direction that says yes wrongly.
- **A button on a screen.** It needs an administrator's token each time, for a check made once or twice. It can be added when there is a use for it.
- **Leaving people out of the answer.** That would hide the very case the cutover is about.

## What follows

- The log is read back to `since`, a thousand entries a call. With no `since` it is read to its start.
- Waymarks leaves out entries of a sensitive space the administrator is not let into. The command says so under every answer.
