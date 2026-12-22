# 1096. A skill is words, and the person approves each one the agent writes

December 22, 2026 · agents lane, P26-01

## The question

The plan put skills after the sandbox, because it meant them to run as code. The owner asked for skills now, with no sandbox. What is a skill without one, and what stops a page the agent read from writing one?

## The decision

- **A skill is instructions:** a name, one line that says what work it is for, and how that work is done. Nothing in a skill is run. A SKILL.md can be pasted in, and only its words are taken.
- **Every call names the skills that are on.** Their instructions are sent only once the agent has loaded the skill with `load_skill`, so a long list costs little.
- **The agent can write one** with `save_skill`, when the person asks it to remember how something is done, corrects how it did it, or it has done the same errand the same way before.
- **Each one it writes asks, new or changed.** No policy, no leave for a task and no Always covers `save_skill`. What a skill says goes into every chat from then on, so it is the one place where something planted in a page could last. The person reads the words on the card. This is the plan's own rule: approved once when new, and again on every change.
- **A loaded skill counts as the person's words in the review of a step** (decision 1051). They wrote it or approved it word for word, so a step it calls for follows from what they asked. Without this a skill's own steps would each show a card after the chat read a page.
- **Every version is kept,** twenty back, and Put back restores the last.
- **It is not offered in a run nobody watches.** No one would be there to answer.

## Why not another way

- **Waiting for the sandbox.** The part that needs it is a skill that runs as a program. How the owner wants a thing done needs none, and is most of the use.
- **Folders on the disk.** One row in the person's own sealed database is one change, is backed up with everything else, and is out of any other person's reach.
- **Sending every skill whole in every call.** Each reply would pay for all of them.

## Not built

- **Noticing by itself that an errand was done twice.** The agent is told to offer a skill when it sees it has done the same thing before; nothing looks back over old chats for it. That is the deep pass of phase 22.
- **A skill that runs as code,** which waits for phase 25.
