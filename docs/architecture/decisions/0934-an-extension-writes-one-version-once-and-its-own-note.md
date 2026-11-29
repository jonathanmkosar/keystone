# 0934. An extension writes one version, once, and a note of its own

November 29, 2026 · decided in P8-09

## The question

When a task that extends a report ends, what is written where?

## The decision

- **One version of the same artifact**, written with `artifacts.Update` under the task's own request id, after the note, as research mode writes its report (decision 0525). A version of that artifact already written for that request id is it, so a restart writes it once.
- **The artifact gone** (the person deleted it): the report is saved as a new artifact of the chat, with the report's title.
- **A held task** (its own chat was sent sensitive content, the chat it started from is not held): what it found stays in its own chat, as a new artifact there, and the report in the chat it started from is not changed (decision 0524). The note says so.
- **The note** says the report was brought up to date, its summary (from the new section), that the new version is saved with the change noted, how many sources the section cites that are new to the report of how many the pass read, citations taken out, and the spend. A task stopped or failed says the report is not changed.
- The task keeps, as its sources, every source the report now cites, and as its count of sources read, those this pass read.

## Why

- One artifact with versions is what "the same report" means on the screen: the panel shows the newest, and the versions compare.
- The rules for where a report may go are research mode's, applied as they are.

## What it costs

- Each extension is one more version, and `artifacts.versions_kept` may let the oldest go; the text it built on is also kept on the task.
