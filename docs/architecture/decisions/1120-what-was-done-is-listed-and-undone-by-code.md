# 1120: What was done is listed, and undone by code

December 30, 2026.

An agent that asks less has to say more plainly what it did (`docs/plan/SPEC-version-five.md`, step 2). Each call that changed something is on a list, with an Undo where there is one (`internal/undo`, P23-02).

**The tool's own code says what it did and how to take it back.** It has the answer in its hands: the new event's id, the event as it was. Asking a model to work out the undo later would be slower and could be steered by what it had read.

**Undo is a button and not a request to the agent.** The press runs the kept way back and nothing else. The agent can still be asked to undo something, with its ordinary tools.

**A thing that changed since is left alone.** Undo puts back what the agent did, never what the person did after it.

**An undo that tells other people asks once more.** Taking an event off tells its guests, so the first press shows that and the second does it.

**A connector's tools are listed without an undo.** Nothing in the protocol says how one of its calls is reversed. Their calls are counted in one row a reply, and shown on the whole list only, or a reply that worked in a browser would end in thirty lines.

**The list goes with its chat.** The audit log keeps the call itself after that.

Not done: the brief's own line for what was done by itself. Nothing acts by itself yet.
