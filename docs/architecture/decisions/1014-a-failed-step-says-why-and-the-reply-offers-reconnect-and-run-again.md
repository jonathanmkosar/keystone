# 1014. A failed step says why, and the reply offers Reconnect and Run again

December 3, 2026 · decided in the interface lane, from the owner's canvas board "Chat after a failed brief"

## The question

The board draws a morning brief whose Google steps failed. Each failed step says what could not be done and why ("Google needs a new sign-in"). Under the reply are "Reconnect Google" and "Run the brief again". The work box ends with "Answered with <model>, picked by Auto" and a "How Auto chose" link, and the reply's actions are icons with their names on hover.

Until now a failed step said "failed", and the only reason the page had was the error's words, which are written for the model and may hold a connector's own text. How does the page learn why, without reading those words and without sending anything new to a model?

## The decision

**The tool's own code says why, beside its error, and the page turns a code into words.**

- **On the server.** `tools.Problem` (`Code`, `Connector`) rides on a tool's error (`tools.WithProblem`) and comes out on `Result.Problem`. The error's words are unchanged, so the model and the audit log read what they read before. Two codes: `sign_in_gone` and `unreachable`. The connectors package sets them in `callProblem` (`signingone.go`) from the kind of the error alone: `mcp.ErrRefused` and the new `mcp.ErrUnreachable` for a remote connector; no sign-in stored, a refresh token Google no longer takes, a 401, and the new `google.ErrUnreachable` for Gmail and Calendar, which are named Google. A refresh error reaches a tool as words with any token taken out, so for it Keystone's own sentence is matched, as `noteSignInGone` already does.
- **On the wire.** The `tool_result` event has `code` and `connector`. The `message` event that holds the results, and a chat read again, have `tool_problems` (`id`, `code`, `connector`). Nothing new is kept: a chat read again gets them from the turn's kept `tool_result` events (`internal/turn/toolproblems.go`), read only for a turn with an error result.
- **On the page.** `stepProblems.ts` turns a code into words ("Google needs a new sign-in", "Harbour notes could not be reached") and the row into "Could not read your calendar". Under a reply whose run failed (a tool failed outright, or the turn ended in an error) `ReplyRecovery` offers Reconnect for each connector whose sign-in was refused, to Settings, Connectors, and Run again, which sends the person's message once more.
- **Auto's line** is "Answered with <model>, picked by Auto", and "How Auto chose" opens the turn inspector at its verdict. The effort, the step and the reason moved there and to the line's hover text.
- **The reply's actions** are icons only at every width, with their names as labels and hover text.

## Why

- **No secret and no server's words reach the page as a reason.** A code is one of two fixed words. The error's text, which could hold what a server wrote back, is never read to choose one, so nothing outside Keystone can put a Reconnect button on the screen.
- **The model's record is as it was.** The problem is never in a block, so a provider is sent the same request, and the audit log keeps the same result (`TestAProblemRidesBesideTheWordsAndNeverInThem`).
- **Run again is a plain send.** A new turn with the same words, at the end of the chat, as the person would do by hand. Nothing is retried behind their back, and a tool that changes something still asks first.

## What it costs

- Run again is not offered for a message that carried files: `send` with the words alone would leave them out.
- A reason is known only where Keystone's code knows it. A remote tool that fails by its own account still reads "failed", and its words are in the open row.
- Auto's effort and step are no longer on the line; they are one click away, in the inspector.
- The reply's actions lose their words on a wide screen; a person learns them on hover.

## What would change it

A third kind of failure the person can put right (a budget reached, a model refused), which would be a third code. Run again for a message with files, if `send` learns to send a kept message's blocks again.
