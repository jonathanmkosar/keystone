# 0931. Every turn of a chat with a report carries it

November 29, 2026 · decided in P8-09

## The question

"Answered from the report" means the report is in the turn's context. Which turns carry it, and how?

## The decision

- **Every turn of a chat with a finished report carries its newest version**, whatever the verdict said and whether or not the chat is on Auto: an attached item in the standing part of the request, under `research.followup_report_heading`, cut at `research.followup_report_chars` (20,000 as shipped; zero carries none). It is packed like any attachment, so a small window leaves it out before the conversation.
- Not in a research task's own chat, and not in another chat: only the chat whose artifact it is.
- A report marked sensitive reaches only a call whose every model may read such content. The chat it is in is held, so its calls are such calls; the check is there besides.
- The turn inspector names it `artifact:<id>`.

## Why

- The note in the chat has only the summary. A follow-up answered without the report would be answered from the summary or from nothing.
- Carrying it only on a verdict of `answer` would leave a chat off Auto, or a follow-up whose verdict failed, without it.
- Nothing about the fixed rules changes: the report is already in that chat, and the chat was marked as having read outside content when the note was written (decision 0525).

## What it costs

- Each call of such a chat spends room on the report, up to the cut. A chat that moves on to other things still carries it; the person can take it out with the cut setting, or start a new chat.
