# 0980. Thinking levels are the entry's list and the chat's choice

November 29, 2026 · decided in P10-17

## The question

The owner asked to expose the thinking levels. Until now a chat on a picked model sent no effort and, with `chats.turn_thinking_tokens` at 0, a picked Claude model did not think at all, while Ollama's Qwen thought at its own default on every call. Where do a model's levels come from, where is a person's choice kept, how does it meet Auto's own effort, and what does "off" send? P14-01 also left open whether a registry entry should carry its highest effort.

## The decision

- **The entry lists the levels its model takes**, `thinking_levels`, any subset of `off, low, medium, high, xhigh, max`, kept lowest first and checked by `models.Check`. Not a highest level: a model such as Qwen 3.8 takes low, medium and xhigh and not high, which no ceiling can say. This answers P14-01's question.
- **An entry that lists none takes its adapter's default**, from three settings in `settings/models.json`: Anthropic effort models all six, other Anthropic models off to high, Responses models low to high and never off. A Chat Completions entry has no default, and so no control, until it lists its own: endpoints of that kind differ, and guessing would send a field a server may refuse. The fake provider has fixed test levels.
- **The chat keeps its choice**: `auto` (no row), `off` or a level, through `GET` and `PUT /chats/{id}/thinking`, like its style. The levels each model takes travel on the model route's `ModelInfo.thinking_levels`, so the screen shows only those, and follows the model picker's pending pick.
- **A level the model does not take goes to the nearest one it does**, the lower on a tie, never to off while a thinking level exists, and off goes to the lowest level when there is no off. The server and the screen share the rule and its test cases; the screen shows the level that will be sent and says so.
- **A chosen level wins over the router's effort and is not capped by `router.max_effort`.** That setting is Auto's ceiling for the efforts the router picks ("Auto's highest effort"); a level the person picked by hand is theirs, and the monthly cap and budgets still guard spend. `auto` keeps everything as it was: the router's effort on Auto (moved to the model's nearest level), and on a picked model no effort and the thinking allowance.
- **Off is a request field of its own**, `seam.Request.NoThinking`, with no effort and no thinking tokens. The Chat Completions and Responses adapters send it as the effort `"none"` only to an entry that lists `off`; the Anthropic adapter needs nothing, since no effort and no budget already ask for no thinking.
- **An entry's list is the owner's word that the endpoint takes the field**, so a Chat Completions entry with a list is sent `reasoning_effort` by the level's name without `chat_completions.send_reasoning_effort`, which keeps its meaning for entries with no list.

## Why

- The owner's local model is the reason for the item, and it is neither graded like Claude nor binary; only a per-entry list describes it.
- Keeping the choice per chat matches the style and the model, which a person also sets per chat.
- Off as its own field keeps "no effort" meaning "as before effort existed", which every golden body depends on.

## What it costs

- The route event and the turn's row still record the router's effort on Auto, not the level the person chose over it.
- Whether Ollama's `/v1` endpoint honours each graded level for Qwen is not known; `none` for off is the best supported. The owner's `qwen-mac` entry needs its levels listed before its control appears.
- A Responses model that takes `none` must list its own levels to be offered Off.
