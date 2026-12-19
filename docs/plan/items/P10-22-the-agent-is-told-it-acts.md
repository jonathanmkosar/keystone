# P10-22. The agent is told it acts for the person, and how its browser stands

Status: provisional: waits on the owner's try in his own chat
Lane: agents
Depends on: P10-10, P10-11
Owner gate: Browser use on for himself, in Settings, General. A search key in Settings, Web search, if he wants keyed search.
Built without the gate: Everything.
Scope: The owner's chat of December 19, 2026, where his agent said it had no browser, would not take a sign-in and sent him to do it by hand. A call that offers tools now says the agent acts for the person, how a sign-in goes while the browser is on, and which switch turns it on while it is off. The search error names the screen.
Proof: `go test ./internal/turn -run TestTheAgentIsToldItActs`: with the browser off a call names the switch and describes no sign-in; with it on a call describes the sign-in card; a reworded paragraph is used and an emptied one adds nothing.

## Built, December 19, 2026 (agents 038, decision 1040)

1. `internal/turn/acting.go`: `withActing`, and the settings `agents.act_for_me_text`, `agents.browser_off_text` and `agents.browser_sign_in_text`.
2. `internal/loadtest/fast.go` adds the same paragraphs.
3. `web.NotSetUp` names Settings, Web search.
4. `docs/architecture/browser-use.md`, "What the agent is told".

## What is left

- The owner's try: turn Browser use on, ask the agent to sign in to a site, and see the sign-in card.
- Fewer cards for a task he gave, and a way for the agent to save a key it fetched: P10-23.
