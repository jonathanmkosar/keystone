# Code it writes, sealed off

Folders: `internal/sandbox` (the engine, the helper process, the `run_code` tool), `internal/turn/code.go` (the calls code makes), `internal/tools/caller.go`, and the step's words in `web/app/src/codeWords.ts`

A model may write JavaScript and run it, to count, compute, sort, compare or convert exactly, or to go through many things in a loop. The code reaches only what its call names. Built in P25-01, decision [1123](decisions/1123-code-runs-in-a-sealed-engine.md).

## What the call names

| Field | What it gives |
| --- | --- |
| `what` | A few words for the person: the step's line, and the card's if they set the tool to ask |
| `code` | The JavaScript. `return` and `await` work at the top |
| `files` | Attached files and artifacts of this chat, by name or id. The code gets their text with `read(name)` |
| `tools` | The tools it may call with `call(tool, input)` |

It prints with `print` or `console.log`. `save(name, text)` keeps an artifact in the chat; the same name again is a new version. There is nothing else: no network, no disk, no imports, no environment.

## The two walls

1. **The engine.** QuickJS, itself a WebAssembly module, run in Go by wazero. It has no way to open a file or a connection, because it is given none. It stops at `code.time` and `code.memory_mb`.
2. **The helper process.** Each run is a new process of the Keystone binary (`keystone run-code`, not for a person), with an empty environment. It is killed five seconds after the code's time, or when the turn is stopped. On a Mac, `sandbox-exec` holds it too: it writes nothing, connects nowhere, starts nothing, and cannot read the homes, the data folder or the keychains. Windows and Linux have the first wall and the process.

The helper is never believed: the server checks each tool it asks for against the call's own list.

## The calls code makes

Each one goes through `Runner.codeCall`, by the rule every other call goes by: the person's policy and hooks, the views they have, what the chat has read, and the audit log. A call that reads outside content marks the chat.

- Only a tool that reads can be called. One that changes something, or reaches other people, is refused whatever the policy.
- Nobody can be asked from inside a run. A call that would show a card is refused, and the model is told to make it itself.
- Code cannot start code, sub-agents or research, load a skill, or ask for a task's leave.
- One run makes at most `code.calls_max` calls.

## For the person

It runs without a card, since it changes nothing outside Keystone. Settings, Approvals has it as Run code: Ask or Never holds, and Never takes it from the model. Opened, the step shows the code, what it was given, and what came back.

A skill may hold code in its instructions. The person reads it when they approve the skill, and again at each change.

Code that fails is the model's mistake to mend, so it is not on the Fixes screen.

## Settings

A model whose window is under `agents.skill_tools_min_window` is not offered the tool: its words would take the room the reply needs.

`code.time`, `code.memory_mb`, `code.print_max`, `code.save_max_mb`, `code.at_once` and `code.calls_max`, in `settings/agents.json`.

## Not here

Python, packages, a disk that lasts between runs, and running an app. JavaScript is slower here than in a browser: three million additions take about 0.15 seconds.
