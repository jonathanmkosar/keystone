# Hooks

Folder: `internal/hooks`. The turn's side is `internal/turn/hooks.go`. Decision [1097](decisions/1097-a-hook-is-a-rule-and-not-a-program.md).

A person's own checks around a tool call. Rows of their own database: `hooks`, and `hook_runs` for each call one stopped or noted.

## What a hook says

| Field | Meaning |
| --- | --- |
| `moment` | `before` the call or `after` it. |
| `tool` | A tool's name, or a pattern: `gmail_*`, or `*` for any. |
| `words` | The call must hold one of these, in any letter case; after a call, what came back counts too. Empty for any call. |
| `from`, `to` | Times of day in `agents.time_zone`. From after To goes past midnight. |
| `does` | `stop` (before only) or `note`. |
| `say` | The note, or why it stops. The model reads it. |

## In a turn

1. When a step is decided (`approveStep`), a call a hook stops is refused there: no review and no card.
2. As a call is about to run (`runPlanned`), the hooks are asked again. One that stops it now does, whatever was approved. The notes of the others are kept.
3. After it has run, the hooks after it are asked, and every note is added to the result in a block of its own that says whose it is.

A stopped call is in the audit log as refused. When the hooks cannot be read, a call does not run. `internal/hooks` imports nothing of the approval rule, so it has no approval to give.

## Routes

`GET` and `POST /api/v1/hooks`, `PATCH` and `DELETE /api/v1/hooks/{hook}`. Each hook has `says`, a sentence of what it does, and `last`, what it did last and in which chat.

## Settings

`agents.hooks_most` (100), `agents.hook_say_max_chars` (1000).

## The screen

Skills in the side menu, then Hooks (`web/app/src/SkillsPage.tsx`, `/skills/hooks`), under the search it shares with skills. A person whose `skills` view is off does not see it, and their hooks still hold. It is provisional: there is no mockup.
