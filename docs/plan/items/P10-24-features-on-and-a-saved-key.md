# P10-24. Browser use on as shipped, and the agent saves a search key

Status: provisional: waits on the owner's try in his own chat
Lane: agents
Depends on: P10-22
Owner gate: None to build. His try: ask the agent to sign in to his search service and save the key.
Built without the gate: Everything.
Scope: The owner's asks of December 19, 2026: everything enabled out of the box, and an agent that signs in to a site and fetches his key with the user name and password he gives. Browser use ships on. `save_search_key` stores a key the agent read. On a phone the composer's send button no longer drops to a line of its own under a long model name.
Proof: `go test ./internal/tools/web -run TestTheAgentSavesASearchKey`; `go test ./internal/tools/browser -run TestTheBrowserIsOffOnceThePersonSwitchesItOff`; the `browser` check in `verify`.

## Built, December 19, 2026 (agents 039, decisions 1041 and 1042)

1. `agents.browser_use` defaults to on. The `browser` check and two tests hold the new default and prove the off position by switching it off.
2. `internal/tools/web/savekey.go`: `save_search_key` and `SaveOwnKey`. It saves a key only in a chat whose turn runs on a local or trusted model.
3. `agents.browser_min_window`: a model with a window under 16,000 tokens is not offered the browser's tools, so it keeps room for the chat.
4. `web/app/src/phone-sheet.css`: the model's chip takes the room that is left and its name is cut, so the +, the chip, the microphone and send stay on one line.

## What is left

- His try of the whole errand. A bot check on the service's sign-in page opens the sign-in view, where he passes it himself.
- A click on a signed-in site still asks each time. One card for the whole task is P10-23.
