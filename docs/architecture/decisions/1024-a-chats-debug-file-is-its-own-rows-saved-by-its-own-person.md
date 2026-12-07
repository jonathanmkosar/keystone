# 1024. A chat's debug file is its own rows, saved by its own person

December 7, 2026 · asked for by the owner

## The question

A research task "did research on nothing" (decision 1023), and nobody could say what it had been sent. The owner's data is sealed: whoever helps him cannot open his chats, and should not. The turn inspector shows one turn's parts and tokens, not the words a task was given, and not a task's own chat. The owner asked for "a way to debug a full chat. So data dump, maybe a file so we can debug."

## What was decided

**The file is the rows, as stored.** Keystone already records everything a chat does: every message and branch, every turn, what each call was built from, and in the audit log what each model call and tool call was sent and what came back (fixed rule 4). The debug file is those rows written out, table by table, with a line saying what each table is. Nothing is summarised and no second record is kept, so the file cannot disagree with what happened.

**The person saves it, from their own session.** It is one route, `GET /api/v1/chats/{id}/debug`, a person's route like any other on a chat, and a row in the chat's menu. There is no command-line or admin path to another person's chat: an admin does not read a person's chats, and a debug file is no way around that. The person decides who gets the file.

**The chats a task worked in go with it.** A research task and its parts work in chats of their own. A file of the starting chat that left them out would not answer the question that started this.

**It says what it holds before it saves.** A chat's file has what tools read for it, mail and web pages among it. The menu says so, and says to give the file only to someone trusted.

**Keys and tokens are taken out; a file's bytes, the person's location and streamed words are left out.** The audit log's scrubber is run over every value again, because a message is not scrubbed when it is written. A picture's bytes and a location do not help debug a chat and make the file larger or more private than it needs to be.

**An incognito chat has none.** It keeps no record. A file of it would be one.

**A new table is decided on purpose.** The list of tables is in code, with the ones left out and why, and a test fails when a table that names a chat, a turn or a request is in neither. Taking every such table by default was considered and turned down: a later table could hold something that should not leave.

**The size is a setting.** `chats.debug_file_max_mb`, 64 as shipped. The chat's own rows are always whole; the long records are kept from the newest back, and the file says what it left out.

## What this costs

The file can be large for a long chat, and it is built in memory, up to about the setting. It is made on request and kept nowhere.

The format is the schema's. A migration that renames a column changes the file. That is accepted: the file is for debugging the build that made it, and it names that build.

## Not done

- No command writes a file on this computer for the person. The browser's own save is the way, since the web interface and the command line are clients of the same API.
- The page's own reads of the chat are left out of the audit entries, since they crowded the first file made. A read that was refused or failed is kept.
