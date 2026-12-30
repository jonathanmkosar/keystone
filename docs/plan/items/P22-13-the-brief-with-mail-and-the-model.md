# P22-13. The brief with mail and the model

Status: provisional
Lane: agents
Depends on: P22-09, P22-11
Owner gate: Gmail connected, and a local or trusted model.
Built without the gate: Everything, against the stand-in Google and a model that answers what a test says.
Scope: `internal/brief/mail.go`: what the quick pass kept is in the brief, once. A local or trusted model puts the lines in order ahead of the brief's time; with none, the brief comes all the same. "Ask about this" opens a chat about a line, held to models that may read it.
Proof: `go test ./internal/brief`: an order, a silent model, a bad order, a line that says what was not there, told once, the chat.

See `docs/plan/SPEC-version-five.md`, sections 1d and 1e, for what this item answers, and `docs/plan/PARALLEL.md` for lanes and gates.

## Built, December 30, 2026 (agents 070, decision 1115)
