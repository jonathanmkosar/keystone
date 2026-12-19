# P10-24. The agent saves a search key

Status: provisional: waits on the owner's try in his own chat
Lane: agents
Depends on: P10-22
Owner gate: None to build. His try: ask the agent to save his search key.
Built without the gate: Everything.
Scope: The owner's asks of December 19, 2026: everything enabled out of the box, and an agent that fetches his search key and sets search up. `save_search_key` stores a key the agent read. On a phone the composer's send button no longer drops to a line of its own under a long model name.
Proof: `go test ./internal/tools/web -run TestTheAgentSavesASearchKey`.

## Built, December 19, 2026 (agents 039, decision 1042)

1. `internal/tools/web/savekey.go`: `save_search_key` and `SaveOwnKey`. It saves a key only in a chat whose turn runs on a local or trusted model.
2. `web/app/src/phone-sheet.css`: the model's chip takes the room that is left and its name is cut, so the +, the chip, the microphone and send stay on one line.

## What is left

- His try of the whole errand.
- One card for a whole task is P10-23.
