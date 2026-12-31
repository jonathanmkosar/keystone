# Mail in a chat

File: `internal/turn/mail.go`. Built in P22-18, decision [1129](decisions/1129-mail-holds-a-chat-and-the-turn-moves.md).

With `agents.mail_private` on, which it is, a chat that reads the person's mail is sent only to models that are local or trusted, from that step on.

1. A call of a tool named in `agents.mail_tools` (`gmail_search gmail_read`; a name may end in `*`) is about to run, asked for by the model or by code it wrote. `keepMail` holds the chat first (`recall.Hold`). A chat that cannot be held is given nothing.
2. Before the next step, `goPrivate` sees that the chat is held and that the turn's model may not read it. It opens the private model, names it as the turn's, and tells the page. The chat's next message goes there too, since a chat stays on its last turn's model.
3. `privateModel` picks: the first of `routing.fallback_models`, `chats.default_model` and `routing.memory_model` that may read it, can use tools and is allowed by the admin's policy; then the one with the largest window. With none the tool answers that the mail was not read, and what the person can do.

A step the person answered on a card runs in a turn that is opened afresh, so it is held to the same.

What a held chat is, and all that rests on it, is in [knowledge-recall.md](knowledge-recall.md).

## Limits

- Mail pasted into a message, or added as a file, is not seen as mail.
- Calendar events are not mail.
- The test tenant is answered by its recorded turns, on whatever model.
