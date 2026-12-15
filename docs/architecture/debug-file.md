# A chat's debug file

Folder: `internal/debugfile`. The menu row is in `web/app/src/chatMenuItems.ts` and `ChatMenu.tsx`.

One JSON file with everything Keystone holds about one chat, for finding out why a reply or a task went the way it did. A person saves it from the chat's menu, **Debug file**, and gives it to whoever is helping them. It is the answer to "it researched nothing, and I cannot tell what it was sent": the file holds what was sent.

The package reads one setting, `chats.debug_file_max_mb`, and opens no connection. It imports the audit log's scrubber and nothing else of Keystone's. It reads the store of the session's tenant alone, as every person's route does, so it is under fixed rule 1 and changes none of the four.

Decision: [1024](decisions/1024-a-chats-debug-file-is-its-own-rows-saved-by-its-own-person.md).

## What the file holds

The rows of the tenant's own tables that belong to the chat, as they are stored. `tables` in `debugfile.go` is the whole list, each with a line saying what it is, and the file carries those lines in `about.reading`. In short:

| In the file | Tables |
| --- | --- |
| The chat and every message on every branch | `chats`, `messages` |
| Each turn: what it was sent with, the model, how it ended, what Auto chose | `turns`, `turn_messages`, `turn_events`, `router_verdicts` |
| What each model call was built from, part by part | `turn_contexts`, `turn_recall`, `upload_calls`, `chat_summaries` |
| Tasks started from the chat, with what each was asked and returned | `research`, `research_proposals`, `subagents`, `jobs`, `job_events`, `schedule_runs`, `wiki_runs`, `unattended_runs`, `unattended_notices` |
| Every model call and tool call, with what was sent and what came back | `audit_log`, `usage_records` |
| Approvals and what read outside content | `tool_approvals`, `tool_outside`, `browser_site_holds` |
| The chat's own settings and what it holds | `chat_recaps`, `chat_pins`, `chat_skips`, `chat_attachments`, `chat_connectors`, `chat_shared_connectors`, `chat_styles`, `chat_thinking`, `memory_chats`, `memory_passes`, `project_chats`, `share_links`, `chat_files`, `uploads`, `browser_shots`, `artifacts`, `artifact_versions` |

**The chats its tasks worked in are in the file too.** A research task, a sub-agent and a background task each work in a chat of their own, and that is where their work is. `chatsOf` starts from the chat asked for and follows `work_chat_id` down: a research task's own chat, then the chats of its parts. `about.chats` lists each with why it is there. Asked for a task's own chat, the file holds that chat and what is under it, and `about.from` says which chat it was started from; that chat is not in the file.

**The audit log's entries are found by request id.** A turn, a research task, a sub-agent and a background task each make their model calls and tool calls under one request id (`turns.request_id`, `research.request_id`, and so on), so those are the entries taken. The API calls that name the chat in their path are taken too, except the page's own reads: a `GET` that was answered is left out, and one that was refused or failed is kept.

## What is taken out or left out

- **Keys and tokens.** Every value is passed through `audit.Scrub` ([audit.md](audit.md)) and a key reads `[removed]`. The audit log is scrubbed when it is written; a message a person pasted a key into is not, so the file scrubs again.
- **A file's bytes.** A picture or a document inside a message or a request reads `[file data left out: N characters]`, and a stored picture `[N bytes]`. A share link's token is stored as a hash, which reads as its length.
- **Where the person was.** `message_locations` and `location_answers` are not in the file.
- **Streamed words.** The `text` and `thinking` events of a turn are left out; the words are in `messages`.
- **Imports.** A chat imported from another app is not a Keystone chat.
- **An incognito chat has no debug file.** It keeps no record, so nothing of it is handed out as a file. `Build` returns `ErrIncognito` when the chat, or a chat one of its tasks worked in, is incognito, and the route answers 409 `incognito`. The menu does not offer the row.

`about.left_out` says all of this in the file itself.

A test, `TestEveryTableOfAChatIsInTheFileOrLeftOutOnPurpose`, reads the schema of a new tenant and fails when a table with a `chat_id`, `turn_id`, `work_chat_id` or `request_id` column is neither in `tables` nor in `leftOut` with a reason. A new table is decided on purpose, and never joins the file by default.

## How large it is

`chats.debug_file_max_mb`, 64 as shipped, is about the most megabytes a file holds. The chat's own rows are always whole. The long records are what fill a file: what each model call was sent and returned (`audit_log.sent` and `received`), and the records in `turn_contexts`, `chat_summaries`, `upload_calls`, `turn_recall` and `uploads.text`. They are given room in that order, and each table's are kept from the newest row back; a row whose long record did not fit keeps its other columns and says how long the record was. `about.left_out` says how many rows that was and names the setting.

## How it reads

`Encode` writes the head indented and then each table with one row to a line, each row's columns in the table's own order, so a person can read it and `grep` or `jq` can search it. A column whose text is itself JSON, as a message's content and a model call's request are, is written as that JSON and not as one long string.

## The route

`GET /api/v1/chats/{id}/debug` answers with the file as an attachment, `keystone-chat-<the id's first eight characters>-debug-<when>.json`, under a content security policy that allows nothing, so it is a file to save and never a page. A chat that is not the person's is 404, as on every chat route; the isolation drill walks it with the rest.

## The menu

**Debug file** sits above Delete in the chat's menu. It first says what the file holds: every message, what tools read for the chat, such as mail and web pages, and what each model was sent and answered; that keys and tokens are taken out; and to give it only to someone trusted to help. **Save the file** is a link to the route, which the browser saves. The row follows the menu's own rows and is provisional with them.

## To debug a chat with it

1. In the chat that went wrong, open its menu and choose Debug file, then Save the file.
2. For a research task, the row in `research` has `question` and `chat_context`: what it was asked, and what of the chat went with it. Its `request_id` finds its model calls in `audit_log`, where `sent` is the whole request the plan and the report were given. Each part is a row of `subagents`, with its own `request_id`.
3. For a reply, find the turn in `turns`, then its entries in `audit_log` by `request_id`.

The file is the person's data. It does not belong in the repo, which is public.
