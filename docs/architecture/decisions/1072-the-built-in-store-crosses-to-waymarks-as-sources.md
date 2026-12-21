# 1072. The built-in store crosses to Waymarks as sources

December 20, 2026 · decided in the knowledge lane, building P12-01

## The question

A person has one knowledge store (`knowledge.adapter`). A person who began on the built-in store and connects Waymarks (decision [1071](1071-waymarks-is-connected-in-one-step-from-an-address-and-an-administrators-token.md)) would find Keystone remembering nothing. What Keystone remembers must come with them.

In what form does it go, under which token, and what keeps it from going wrong?

## The decision

**Each page and each kept source of the built-in store is sent to Waymarks as a source, unchanged, under the intake token, by a step the person asks for. Nothing is written as a Waymarks page and nothing is removed here.** The whole of it is in `docs/architecture/knowledge-crossing.md`; the choices are these.

- **Sources, not pages.** Waymarks' pages are written by agents in batches, each claim cited to a source. A page that arrives as a source is evidence Waymarks' compile job files like any other. The crossing therefore cannot overwrite a page in Waymarks, and needs only `add_sources`, the grant the intake already has.
- **A sensitive page goes only to a sensitive space.** Waymarks makes a space it does not hold as a normal one. A page from a sensitive group is sent only when Waymarks, read under Keystone's reader, already marks that space sensitive; otherwise it is held and the answer says how to make the space. The label there is what Keystone reads back, and what fixed rule 3 rests on.
- **Remembered by digest.** `knowledge_crossed` keeps what went to which address. Unchanged items are skipped; a changed one is sent as a source that replaces the first, which Waymarks keeps and marks.
- **Counted, with reasons.** The answer counts sent, sent again, already there, held, failed and left, and lists each item that did not go with why.
- **Recorded.** Each send is two entries in the person's audit log, with the name and size and never the words.
- **Asked for.** It runs when the person presses the button, not as part of connecting.
- **One way.** Nothing comes back from Waymarks, and nothing is deleted from the built-in store.

## Why

- **The intake's grant is the smallest that does it.** Writing pages would need an agent with `write_pages` on every space, used for something no job's scope covers.
- **Waymarks' own rule is that a page cites its sources.** Pages written straight in would cite nothing, or cite sources by numbers that mean other sources there.
- **Holding back is the safe way to be wrong.** A sensitive page that waits is found again in the count. One sent to a normal space would be read back as normal, and could go to a hosted model.
- **A digest and not a flag**, because a page edited after it crossed is the case a person would otherwise lose without knowing.

## What was set aside

- **Writing pages in a batch under a migration agent.** More grant, the citation problem above, and a second way of writing pages beside the jobs.
- **Export to a folder and Waymarks' own import.** Two hand steps, and the labels and the count are lost between them.
- **Making the sensitive space for the person.** It needs an administrator's token, which is not kept (decision 1071), and a grant for the reader that the person should see themselves give.
- **Renaming a group Waymarks cannot name.** A silent rename splits a group from its pages on the way back; it is held and said.
- **Moving and deleting.** The built-in store left whole is the way back.

## What follows

- Until Waymarks' compile job has run, what crossed is found by search as sources and is not in the catalog. The runbook says to run compile after sending.
- The other direction, and a merge of two stores, are not built.
