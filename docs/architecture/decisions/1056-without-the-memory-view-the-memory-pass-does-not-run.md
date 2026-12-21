# 1056. Without the memory view the memory pass does not run

December 20, 2026 · decided in P15-04 · provisional: an owner question in `STATE.md`, built on the recommended answer

## The question

The memory view owns the Memory screen, its routes and the knowledge lookups. The memory pass runs after a turn with no route and no tool call, and writes what Keystone remembers. Should it keep running for a person who cannot see or forget what it writes?

## The decision

**No. `turn.Options.SkipMemory` answers true for a person without the memory view.** What is already remembered is kept, and still reaches a chat's context as before.

## Why

- **Nothing is written about a person that they cannot read, correct or forget.** The Memory screen is the only place a person does those three things.
- **It is the cheaper mistake.** If the owner answers the other way, turning the pass back on is taking two lines out of `internal/app/views.go`; pages written meanwhile would have had to be found and removed.

## What it costs

- **A person given `simple` stops building memory**, and their chats are not remembered for the time they were on it. Nothing goes back over those chats when the view returns.
- **Recall is not gated**: pages remembered before still reach the context. A person on `simple` is helped by a memory they cannot open.
