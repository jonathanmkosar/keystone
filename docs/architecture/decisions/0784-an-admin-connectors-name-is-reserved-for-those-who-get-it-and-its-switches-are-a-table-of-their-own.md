# 0784. An admin connector's name is reserved for those who get it, and its switches are a table of their own

November 28, 2026 · decided in P7-10

## The question

"An admin connector's name is reserved: a person's own connector cannot take it" (the spec). Reserved for everyone, or for the people who get it? What of a person who already has a connector of a name the admin wants? And a chat's switches are kept in `chat_connectors`, whose `connector` refers to the person's own `connectors` table: where does a switch for an admin connector go?

## The decision

- **A person's own new connector may not take the name of an admin connector they get**: a general one, or one for them. `POST /api/v1/connectors` answers 409 `reserved`, and `tools/tenant connector add` refuses it. A connector the admin gave another person alone is not reserved for them.
- **The admin may not take a name a person's own connector has**: anyone's for a general connector, that person's for one of theirs (409 `exists`), as an install search provider may not take a person's (P7-06). The admin's names are unique among the admin's.
- **A chat's switch for an admin connector** is kept in the person's database in a new table, `chat_shared_connectors` (tenant migration `20261128T170000_shared_connector_switches.sql`), by name, going with the chat. `Switches` reads both tables; the names never meet.

## Why

- Reserving only what a person gets tells nobody the names of connectors the admin gave someone else.
- Refusing the admin a name in use keeps every tool name a chat is offered its own, so a person's own `notes_search` and the admin's never collide.
- A table of its own keeps the reference from a switch to the person's own connector, which the existing rows rely on.

## What it costs

- An admin who wants a name a person uses must ask them to rename theirs, or pick another.
- A switch for an admin connector that was removed stays until the chat goes; it switches nothing.