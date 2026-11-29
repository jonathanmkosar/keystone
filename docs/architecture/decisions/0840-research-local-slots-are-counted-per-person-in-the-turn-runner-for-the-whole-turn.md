# 0840. Research's local slots are counted for each person, in the turn runner, for the whole turn

November 28, 2026 · decided in P8-10 · provisional on the owner's answer on local slots

## The question

`research.local_slots` limits how many calls to local models a person's research has at once. Where is the count kept, whose is it, and what does one slot cover: one call, or one turn?

## The decision

- **In the turn runner, in memory.** `turn.Runner` keeps, for each tenant, the research turns that hold a slot (`internal/turn/researchslots.go`). It sits beside the runner's other per-tenant memory of the local machine, when it last did not answer (decision [0693](0693-a-local-step-that-does-not-answer-is-routed-again-once-before-anything-is-passed-on.md)). Nothing is written to the record: a restart ends every turn that held a slot, so a count that starts at zero is right.
- **Per person, across tasks.** A tenant is one person. Two research tasks of one person share the slots; another person's research never takes them. The limit is one install setting, the same for everyone.
- **One slot is one turn.** A research turn takes a slot before the router is asked and keeps it until the turn ends, however it ends. The turn holds its step for every tool step, since a thinking block goes back only to the model that wrote it, so a slot given back between calls could not be used by anything else of that turn, and a turn that lost its slot halfway could not move.
- **Taken before the verdict.** Taking the slot before routing means a research verdict asked of a local decision model also stays inside the slots. When the router then chooses a step that is not local, or the message is routed again because the local machine did not answer, the slot is given back at once.
- **Which turns are research's** is the research package's to say (`research.InResearch`, given to the runner as `turn.Options.ResearchChat`): a task's own chat, where its plan and its report are written, and its parts' chats. The turn package learns nothing else about research.

## Why

- The turn is where the step is chosen and the call is made, and the only place that sees every research turn of a person, whichever task it belongs to.
- In memory is enough for a count of things that are running now, and costs nothing per call.
- Per person matches what the brief protects: the person's own live chat on the local model.

## What it costs

- A research turn that waits on a tool, a web search or a page, holds its slot while the local model is idle.
- A research turn that reserved a slot and was routed to a hosted step held it for the length of its verdict, and another research turn routed in that moment moved up when it need not have.
- Two servers on one data folder would each count on their own; Keystone runs one.
- The slots are a person's, not the machine's: two people's research can each hold their share of one machine. The owner runs Keystone for one person today.
