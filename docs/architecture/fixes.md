# What went wrong, and its fixes

Folders: `internal/fixes` (the list, and how an answer is held to a check), `internal/turn/fixes.go` (what is noticed, the look, what a yes does, and the routes), and the screens in `web/app/src/Fixes.tsx`

When something goes wrong, Keystone finds where the fault was and offers the one change that would stop it. Built in P27-01, decision [1122](decisions/1122-a-fix-is-tried-before-it-is-shown.md).

## What puts a thing on the list

| How | When |
| --- | --- |
| `wrong` | The person presses Not right under a reply, and may say what it should have been. |
| `undone` | They take back what was done ([undo.md](undo.md)). |
| `declined` | They say no to a step. |
| `loop` | A breaker stops a run that goes round in circles ([tool-loop.md](tool-loop.md)). |
| `tool` | A tool fails `fixes.tool_fails` times with no success in between. A success takes it off. A call refused or stopped is not counted. |
| `case` | A case that passed fails, after a skill changed. |

The same thing again is one row, counted. Nothing is noted in an incognito chat, or with `fixes.on` off. A step undone or declined is on the screen only when something came of it.

## The look

A thing that rested `fixes.rest` is looked at every `fixes.every`, while no reply is being written and the person's unattended work is not paused. Not right, and Look now, are looked at at once. One look runs at a time.

A failing tool is judged by code: one that reaches outside Keystone is `outside`, and one that does not is a `bug`. Everything else is one call through `Runner.Aside`, so only to a model that is local or trusted, by the memory rule of the routes (`routing.memory_model`). It is given what the person wrote in the chat, the reply, the skills it loaded, the remembered facts that share a word with them, and the settings of `fixes.settings`. It answers with a cause and one change. A look that fails is tried three times.

## What comes of it

| Cause | What happens |
| --- | --- |
| `memory` | The fact is corrected at once when every new word of it stands in the person's own words (`FromPerson`), and is told under the reply with Undo. Otherwise it waits for a yes. |
| `skill` | A changed or new skill waits for a yes, after its trial. |
| `setting` | A new value waits for a yes. It is not tried: a setting has no reply to look at. |
| `outside` | It is said. |
| `bug` | A write-up is made by code: the tool's name, how often, the build, and steps with invented data. It holds nothing the person wrote. |
| `none` | Nothing. |

**The trial.** The look names a check that code can judge: words the reply must or must not have, a tool it must or must not call (`Must`). The person's request is asked again with the skill as it is, and must fail; then with the new words, and must pass; then every case the skill has must still pass. Otherwise nothing is proposed. No tool a trial asks for is run.

**The case.** A yes keeps the request and its check. The cases of a skill whose words changed are tried again in the next round, and Try them all tries every one. One that fails is on the list. A case goes with its fix.

**What no fix may touch.** `MayPropose` refuses a setting of the approval rule, the review, the breakers, sign-in, spending, sharing, models, connectors or money, even when the install's list names it. The test in `internal/fixes` reads that. A yes is checked again when it is given.

A proposal that waits is one line on the person's problems, so it is on Operations and at the brief's foot.

## The routes

| Route | What it does |
| --- | --- |
| `GET /api/v1/fixes` | The list, the cases, and whether it is on. |
| `POST /api/v1/chats/{id}/turns/{turn}/wrong` | Not right, with `note`. 409 `off` in an incognito chat. |
| `POST /api/v1/fixes/{fix}/look` | Looks now, behind the answer. |
| `POST /api/v1/fixes/{fix}/apply` | Yes. 409 `changed` when the skill is no longer as it was tried. |
| `POST /api/v1/fixes/{fix}/decline`, `DELETE /api/v1/fixes/{fix}` | No, and off the list. |
| `POST /api/v1/fix-cases/run` | Tries every case. |

## The tables

`fixes` and `fix_cases` in the person's store, in `internal/tenant/migrations/20261230T230000_fixes.sql`. The rows go with their chat, and are in the debug file of it.

## Limits

- A trial is made on the private model. A chat on another model may take the same words differently.
- A trial is one call with the request alone, without the chat before it. A fault that needs the earlier messages is not found by it, and then nothing is proposed.
- Words are matched as they are written. "At the start" is not something a check can see.
