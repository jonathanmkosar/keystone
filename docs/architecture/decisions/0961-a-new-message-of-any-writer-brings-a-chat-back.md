# 0961. A new message, whoever writes it, brings a chat back from the archive

November 29, 2026 · decided in P10-13

## The question

The contract says a new message in an archived chat brings it back, as a new message moves a chat to the top. Is that only the person's message, or any message written into the chat: a reply, a background task's or a scheduled run's message?

## The decision

Any message. `chat.Append` clears `archived` in the same `UPDATE` that sets `active_at`, so the two always go together: a chat at the top of the list by its activity is in the list. That includes a reply that finishes after the person archived the chat, and a message a scheduled run writes into its own chat.

`chat.Import` writes a chat that is new to the record, never archived, so it needs nothing.

## Why

- The contract ties the return to the move to the top, and the move to the top is `Append`'s, for every writer. Splitting them would let a chat sit at the top of its activity and out of every list, with new words in it nobody sees.
- One statement, one place: nothing in the turn runner, the jobs or the schedules needs to know about the archive.

## What it costs

- A person who archives a chat while its reply is still being written sees it come back when the reply lands. That is the reply they asked for; the screens can archive it again.
- A scheduled run that writes into its own chat brings that chat back each time it runs. Archiving a scheduled run's chat is therefore a way to tidy it until its next run, not to silence it; turning the schedule off does that.
