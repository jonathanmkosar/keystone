# P10-26. The agent asks to open a site the block list closes

Status: provisional: waits on the owner's try in his own chat
Lane: agents
Depends on: P10-09
Owner gate: None to build. His try: a site on the list, in a chat.
Built without the gate: Everything.
Scope: The owner's ask of December 19, 2026, after his agent told him a block list stood in its way: "How do we do that? Can you add Google to the allowed list? Can you add a tool so we can do it". Google's sign-in page came off the shipped list in P10-25. This is the tool.
Proof: `go test ./internal/tools/browser -run TestThePersonAllowsASiteTheListCloses`; `go test ./internal/turn -run TestOnlyThePersonsAnswerOpensASiteTheListCloses`.

## Built, December 19, 2026 (agents 042, decision 1045)

- `browser_allow_site`: lists the site for the person, which opens it for them alone.
- It asks under every policy but `never`, and `always` is refused for it.
- Every refusal by the block list tells the agent to call it.

`docs/architecture/browser-use.md`, "Allowing a site".

## Not built

- Nothing changes the install's own list from a chat.
- The web app's Signed-in sites screen was not changed: an allowed site shows there as a site never signed in to.
