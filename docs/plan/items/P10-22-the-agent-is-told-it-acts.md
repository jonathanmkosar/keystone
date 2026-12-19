# P10-22. The agent is told it acts for the person

Status: provisional: waits on the owner's try in his own chat
Lane: agents
Depends on: P10-11
Owner gate: A search key in Settings, Web search, if he wants keyed search.
Built without the gate: Everything.
Scope: The owner's chat of December 19, 2026, where his agent would not do an errand he gave it and sent him to do it by hand. A call that offers tools now says the agent acts for the person. The search error names the screen.
Proof: `go test ./internal/turn -run TestTheAgentIsToldItActs`: a call that offers tools carries the paragraph; a reworded paragraph is used and an emptied one adds nothing.

## Built, December 19, 2026 (agents 038, decision 1040)

1. `internal/turn/acting.go`: `withActing`, and the setting `agents.act_for_me_text`.
2. `internal/loadtest/fast.go` adds the same paragraph.
3. `web.NotSetUp` names Settings, Web search.
4. `docs/architecture/tool-loop.md`, "What the agent is told".

## What is left

- The owner's try: give the agent an errand its tools can do, and see it done without a lecture.
- Fewer cards for a task he gave, and a way for the agent to save a key it fetched: P10-23.
