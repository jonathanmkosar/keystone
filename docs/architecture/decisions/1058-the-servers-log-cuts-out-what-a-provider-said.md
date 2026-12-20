# 1058. The server's log cuts out what a provider said

December 20, 2026 · decided in P15-05

## The question

The spec says the server's own log carries no person's content. The admin's drill found five lines that did: a chat's title, a memory pass, a recap, a chat's summary and a step's review that failed each printed the provider's message, and a provider may quote what it was sent. Where is that stopped?

## The decision

- **In the log.** `api.Log.Withhold` is told the kind and the message of each failed model and embedding call, and no later line repeats the message. `Printf` also cuts the message of any `seam.Error` among its own arguments.
- **The line says the kind of failure** (`invalid`, `unavailable`) and that the words are in the person's own audit log, where they already were.
- **A refusal at a spending limit stays**: those are Keystone's words.
- The log looks for the last 64 messages, and for none under four characters.

## Why

- **The five lines are in five files, and each was written by someone who did not see the leak.** The message is joined into a reason, and the reason into an error, before it is printed. A sixth line would be written the same way.
- **One of them is the step review**, which is kept as it is.
- Dropping the reason from each line would have cost the kind as well, which is what someone reading the log needs.

## What it costs

- **The server's log no longer says what a provider said**, also when it was harmless ("connection refused"). Whoever runs the install sees `unavailable`, and the person's audit log has the rest.
- The log keeps the last messages in memory while the server runs.
- A message changed before it is logged, cut short or quoted, would not be found. None is today: the drill reads the lines.
