# 0804. A recorded verdict answers only the questions it was asked

November 28, 2026 · decided in P8-07

## The question

The fake provider refuses a recorded decision whose answers do not fit the request one for one, as a real endpoint's would be refused (P14-02). The router now asks two questions or three, depending on whether the kind question is wanted. Must every recorded verdict be written twice?

## The decision

- **The fake provider leaves out a recorded answer to a question the request did not ask**, before it checks the rest (`internal/adapters/fake/asked.go`). A request that asks a question the script does not answer is still refused, as before.
- **The test tenant's recorded verdicts answer `kind`**: each script of `fixtures/test-tenant/turns/router.json` gained one line, and `research-suggested.json` holds the two messages that are sorted as research, one at 0.86 (the card) and one at 0.55 (the action).

## Why

- One verdict per message keeps the recordings readable, and the turn package's tests, whose runner has no research runner, are answered by the same file as the real server.
- A missing answer is still a fault, so a recording that forgot `kind` fails the way a real decision model's incomplete answer would.

## What it costs

- A recording can carry an answer nothing asks for without failing; the router's tests check what the router asks.
