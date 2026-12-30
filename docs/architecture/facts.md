# Facts that know when they were true

A knowledge store keeps what it was told. It does not know that a later fact took an earlier one's place. Keystone keeps that in a ledger of its own, and reads every store through it (P22-06).

Code: `internal/knowledge/facts` (the ledger and what compares), `internal/knowledge/replaced.go` (what a store's answers become), `internal/turn/facts.go` (the memory pass and the Memory screen).

## The ledger

`memory_facts`, in the person's second sealed file, `watch.db`. One row for each fact a memory pass added: its words, the store, space and source it went to, the chat it was said in, the day it was so from, and, once replaced, the day it stopped and which fact took its place. Facts kept before there was a ledger are brought over once, with the day each was learned.

Facts from mail will be rows with no store (P22-11): they stay in this file.

## Comparing

Every `knowledge.facts_tick`, each new fact is shown to a model beside up to `knowledge.facts_compare_most` known ones, the most alike first (decision 1113). The model answers two lists of numbers: which say the same, and which are now out of date.

- The call has no chat, so it goes only to a model that is local or trusted.
- With no such model answering, the fact waits, and nothing is closed.
- An answer that does not read is asked for three times. A number that is not on the list, or more than `knowledge.facts_replace_most` at once, refuses the whole answer. Then the fact stands beside the others.

A replaced fact is closed with the day. It is never erased. What was said again and again ends together.

## What a store answers

`knowledge.Open` wraps every adapter, so this holds for the built-in store, Waymarks and any later one:

| Asked for | What comes back |
| --- | --- |
| A search | A source whose facts were all replaced is left out. One with some replaced says which |
| A source | Its words as they are, with a line for each fact that is no longer so |
| A page | Its words as they are, with a line for each replaced fact among the sources it cites |

A line reads: No longer so since 2026-12-04: "...". Now: "...". Recall, the lookups and the job that compiles pages show the lines to the model. The page's own text is never changed by them, so a page that is changed and saved does not carry them.

A fact of a sensitive space is never said beside an ordinary page: the line then says only that what replaced it is in a sensitive space (fixed rule 3). Marking a space sensitive or normal takes its facts along.

## The person's say

The Memory screen strikes a replaced fact through, with the day and what is so now, and **Still true** beside it: `POST /memory/still-true`. The ledger then holds both, and does not compare them again.

Correcting or forgetting a fact is followed in the ledger. No word of a forgotten fact is kept, and what it had replaced is so again.

## What this does not cover

A fact someone wrote by hand on a page has no row here. Waymarks' own source dates, and its mark for a source that was replaced, are the guide there.
