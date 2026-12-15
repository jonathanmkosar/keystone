# P10-17. Thinking levels a person can choose

Status: provisional: waits on the owner's look, and his `qwen-mac` entry's levels with one message at each
Lane: interface
Depends on: P14-01, P14-04, P9-05, P10-07
Owner gate: None. The owner's look, and his `qwen-mac` entry's levels.
Built without the gate: Everything. The levels Ollama's Qwen takes through its `/v1` endpoint are not tested live.
Scope: The owner's ask of November 29, 2026: "We should expose the thinking levels." A registry entry may list the thinking levels its model takes, with a default by adapter when it lists none. Each chat keeps a choice, Auto, Off or one of the levels, read and written through its own route as its style is. A turn puts the choice on the request; Off sends no effort and no thinking, and to a Chat Completions entry that lists its levels it sends `reasoning_effort: "none"`. The composer has a Thinking control beside the model picker on a computer and a Thinking row in the phone's + sheet, showing only the levels the chat's model takes.
Proof: Go tests for the entry's list, the defaults, the nearest level, the chat route, the turn's request and the Chat Completions body; web tests for the control's words and its nearest level; verify green.

See `docs/plan/PLAN.md` for the intent and `docs/plan/PARALLEL.md` for lanes and gates. There is no mockup: the control is built from the tokens (`design/README.md`) and is provisional.

## Plan

Branch `interface/p10-17-thinking-levels`, cut from `reboot` at f59c113. Decision 0980, journal `docs/journal/2026-11-29-interface-020.md`.

1. **The levels in the registry** (`internal/models/thinking.go`): the vocabulary off, low, medium, high, xhigh, max; `thinking_levels` on an entry, optional, any subset, kept lowest first, checked in `models.Check` (known, no repeats, not off alone, only for an entry with `thinking`); `LevelsFor`, the levels a person may choose for a model: the entry's own list, or a default by adapter from settings (Anthropic: with or without `anthropic.effort_models`; Responses, never off; Chat Completions none, the endpoint is unknown; the fake provider's test levels); `NearestLevel`, a choice a model does not take moved to the nearest one it does. The package still reads no setting: the defaults come in as an argument.
2. **The settings** (`settings/models.json`): `models.thinking_levels_anthropic`, `models.thinking_levels_anthropic_effort`, `models.thinking_levels_responses`. A Chat Completions entry has no default (decided while building: a default would have to be sent without the entry's word that the endpoint takes it).
3. **The chat's choice** (`internal/turn/thinking.go`, a migration for `chat_thinking`): `GET` and `PUT /api/v1/chats/{id}/thinking`, `auto` with no row. The model route's `ModelInfo` and the registry route's rows carry each model's levels.
4. **The turn**: `build` puts the choice on the request. Auto keeps today's behaviour, the router's effort on Auto moved to the model's nearest level; a level is the request's effort and wins over the router's (not capped by `router.max_effort`, which is Auto's own ceiling); Off sends no effort and no thinking (`seam.Request.NoThinking`). `routing.For` clears off for a fallback model without thinking; each adapter moves an effort to the levels its entry lists (`Model.Takes`).
5. **The adapters**: Chat Completions sends `reasoning_effort` as the level's name for an entry that lists levels, without the global setting, and `"none"` for Off; an entry with no list keeps `chat_completions.send_reasoning_effort`'s meaning. Responses sends effort `"none"` for Off only to an entry that lists off. Anthropic already sends no thinking with no effort and no budget.
6. **The screen** (`ThinkingPicker.tsx`, `thinkingWords.ts`, `thinkingCalls.ts`): beside the model picker on a computer, a row of the + sheet on a phone (decision 0590), the levels of the model the picker shows (on Auto, every level the ladder's models take), with plain names; hidden for a model with none. A choice the model does not take shows the level it gets. The new chat screen's pick is applied to the chat its first message makes, as the style's is. The model form gets a Thinking levels row.
7. **Proof and write-up**: Go and web tests, the OpenAPI document, `web/dist`, `docs/architecture/models.md`, `turns.md`, `web.md`, a decision record, journal `docs/journal/2026-11-29-interface-020.md`, `STATE.md`.

Left out: a per-person default thinking level for new chats (a new chat starts on Auto); levels in the turn inspector beyond the request the audit log already holds.

## Result

Built, November 29, 2026, on `interface/p10-17-thinking-levels`. Journal `docs/journal/2026-11-29-interface-020.md`, decision 0980, "Thinking levels" in `docs/architecture/models.md`, `turns.md` and `web.md`.

- **The registry**: an entry may list `thinking_levels`, any subset of off, low, medium, high, xhigh and max (a model such as Qwen 3.8 lists off, low, medium and xhigh); `models.Check` refuses an unknown level, one twice, off alone, and a list without `thinking`. An entry with none takes its adapter's default from three new settings; a Chat Completions entry has none until it lists its own. This answers P14-01's open question.
- **The chat's choice**: `GET` and `PUT /api/v1/chats/{id}/thinking`, `auto` by default, kept in `chat_thinking`. The model route's models carry `thinking_levels`, a chat on Auto `auto_thinking_levels`, and the registry route's rows their levels.
- **The turn**: auto keeps the call as it was (the router's effort on Auto, moved to the model's nearest level); a level is the effort, moved to the nearest the model takes, over the router's and not capped by `router.max_effort`; off is `seam.Request.NoThinking` with no effort and no thinking tokens.
- **The adapters**: Chat Completions sends a listed entry `reasoning_effort` by the level's name without the global setting, and `"none"` for off when it lists off; Responses the same with `reasoning.effort`; Anthropic needs nothing for off.
- **The screen**: a Thinking control after the style picker, just before the model picker, and a "Thinking" row of the phone's + sheet whose levels open in the sheet; only the levels the shown model takes, with plain names (a model that lists off and one level shows On); hidden for a model with none; a choice the model does not take shows what it gets. The model form has a "Thinking levels it takes" row.
- **Proof**: Go tests in `internal/models`, `internal/seam`, both adapters and `internal/turn`; `test/thinkingWords.test.ts`; `npm test` (241) and `npm run build`; `web/dist` rebuilt; the control seen on a stand-in Keystone on port 7967 at desktop width in light and at 375 by 812 in dark; `go run ./tools/verify` green.
- **Provisional**: the owner's look, and his `qwen-mac` entry's levels with one message at each level to see what Ollama's `/v1` honours.
