# 0785. An admin connector runs for the caller, with a session for each person

November 28, 2026 · decided in P7-10

## The question

"Each call runs for the person who made it. It is in their audit log, and the admin's count gains one. A session with an admin connector is kept for each person (`connectors.Pool` keyed by person and connector)" (the spec). How does it go through the code a person's own connector uses?

## The decision

- **The same path.** `Pool.ForCall` offers the admin's connectors after the person's own, as `tools.Tool`s in the same run map, so the turn runs them through its registry: recorded before and after in the person's own audit log, timed, and checked by their approval policy for each tool (their policies, from `Pool.Known`). Outside content and `load_tools` behave as for their own.
- **A session for each person and connector**, under the pool key `<tenant>/shared:<name>` (a person's own connector's name has no colon). The token is read from the install vault for each session, and taken out of anything the server sends back.
- **Each call is read again** before it is made: a connector moved to another person, switched off for them, disabled or removed since it was offered is not called ("no longer one you get").
- **The ledger lets it through** (`sharedservice.Admit`, service `connector:<name>`, person the caller), counting it for the install and the caller, or refuses it with when it is expected back; its outcome moves the state.
- What the admin's server listed is kept once, in `data/admin/connectors.db`, for everyone.

## Why

- One path keeps the four fixed rules where they are: no new way for a call to skip the audit log or the approval rule.
- A session per person keeps one person's server state (an MCP session id) from serving another.

## What it costs

- An admin connector used by five people holds five sessions; each closes after `agents.connector_idle_timeout`.