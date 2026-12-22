# P24-01. Steering

Status: provisional
Lane: agents, interface (and the iPhone app's repo)
Depends on: nothing
Owner gate: his try on his own work
Scope: Asked for by the owner on December 22, 2026, before phase 23. A message sent while a turn works joins it at its next step, waits for it, or stops it. A card that waits no longer holds the chat.
Proof: A message sent while a tool runs is in the next model call, and a call after it that would change something has not run. The review of a later step is given the message. A restart loses none.

See `docs/architecture/steering.md` and decision 1095.

## Where it stands

Built on December 22, 2026: the server and the web app, and the iPhone app in its own repo. The proof is `internal/turn/steer_test.go`. Provisional until the owner has steered a real task.
