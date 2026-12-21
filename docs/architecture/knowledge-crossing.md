# The way across from the built-in store to Waymarks

`internal/knowledge/crossing` · P12-01 · decision [1072](decisions/1072-the-built-in-store-crosses-to-waymarks-as-sources.md)

A person has one knowledge store. One who began on Keystone's built-in store and then connects Waymarks would otherwise start again with an empty memory. The crossing sends what the built-in store holds to their Waymarks, so nothing Keystone remembers is lost by the change.

## What goes, and as what

Everything goes as a Waymarks **source**, unchanged, under the intake token (`keystone-intake`, which may only add sources):

- **Each page**, as its title and its Markdown body, named by its path (`garden/beds.md`), into the Waymarks space named as its group here. Its origin reads "Keystone's built-in memory, the page home/garden/beds".
- **Each source the memory pass kept from chats**, whether a page cites it or not, with its own name, date and origin, and "by way of Keystone's built-in memory" after the origin.
- **Not** a source the person asked Keystone to forget (withdrawn), and not vectors: Waymarks makes its own.

Nothing is written as a Waymarks page. Waymarks' pages are made by its jobs from sources, each claim cited; the compile job files what crossed the same way it files anything else. So the crossing cannot write over anything in Waymarks, and needs no token that can.

A page's citations are carried: `[[source:s3]]` becomes `[[source:41]]` when the built-in source `s3` crossed as Waymarks' source 41. A citation of a source that did not cross is taken out, because its number would mean another source there. Sources are sent before pages for that reason, and a page whose cited source failed to go this time is left for the next send, since sent now it would lose the citation for good.

Nothing is taken out of the built-in store. It stays as it was, and switching `knowledge.adapter` back to `built-in` reads it again.

## Three rules it holds to

1. **A sensitive page keeps its label.** A page from a group marked sensitive here goes only to a Waymarks space that Waymarks itself marks sensitive, as read under Keystone's reader. That label is what Keystone reads back with the page, and what keeps it from a model that is not local or trusted (fixed rule 3). With no such space the page is **held**, and the answer says what to do: mark the space sensitive in Waymarks and name it in the grants of `keystone-reader` and `keystone-intake`. Waymarks makes a space it does not hold as a normal one, which is why a sensitive page is never sent to a space that is not there yet. A page marked sensitive here after it went cannot be taken back by a token that only adds: the next send names it and asks for the space to be marked in Waymarks.
2. **Nothing goes twice.** The table `knowledge_crossed` keeps, for the Waymarks at one address, each page or source that went, a digest of what was sent and the id Waymarks gave. A second crossing skips what is unchanged and sends what changed as a source that **replaces** the first (Waymarks keeps both and marks the old one). When the old one is gone or was replaced by someone else, the changed text goes as a source of its own. The row is written after Waymarks answers, so a stop in between sends that one item once more and never loses one. One person's crossings run one at a time: a second, asked for while one runs, answers 409 `busy` and sends nothing.
3. **Every send is in the person's audit log**: actor `memory.crossing`, action `waymarks_add_source`, a started line and an ended line, with the space, the name and the size of what went and the id it got. A page's words are never in the log.

## What is held, failed or left

The answer counts six outcomes, and lists every item that did not simply go, with why:

| Outcome | Meaning |
| --- | --- |
| `sent` | Went, for the first time. |
| `sent_again` | Changed here since it went, and went again as a replacement. |
| `already` | Went before and is unchanged. Not sent. |
| `held` | Keystone did not send it (sensitive with no sensitive space there), or Waymarks would not take it as it is (a group name Waymarks cannot use as a space name: lower-case letters, digits and hyphens only). Sending again does not help until the cause is put right. |
| `failed` | Waymarks refused it or did not answer. After three in a row the rest are `left`. |
| `left` | Not tried, because Waymarks stopped answering or a source the page cites did not go. |

When Waymarks is not set up, or does not say which of its spaces are sensitive, nothing is sent at all and the call answers 503.

`knowledge.crossing_max_items` (2000) is the most one crossing sends. When there is more, `more` is true and sending again takes the next ones.

## The routes

Both are in `internal/wikijobs/move.go`, for the signed-in person's own store.

- `GET /api/v1/knowledge/waymarks/move` counts what the built-in store holds against what has crossed, in `counts`: `pages`, `sources`, `sent`, `changed` and `waiting`. It says whether a send `can` be tried, and the `problem` when not. It calls no Waymarks.
- `POST /api/v1/knowledge/waymarks/move` sends. It answers 409 `not_set_up` when the person's store is not Waymarks, 409 `busy` while another send runs, 503 `unavailable` when nothing could be sent, and otherwise the counts and the items.

On the Memory screen the same two are the line "Keystone's own memory holds 3 pages and 2 notes that are not in your Waymarks" and the button **Send them to Waymarks**, shown when the store is Waymarks and something waits (`web/app/src/MemoryWaymarks.tsx`, its words in `waymarksMove.ts`).

## The adapter's part

`waymarks.OpenIntake` and `(*Intake).Send` (`internal/knowledge/waymarks/send.go`) send one whole text as a source, with an optional `replaces`. They are not part of `knowledge.Store`: `AddSource` takes facts and writes them as a list, and no other store takes a text this way.

## Checked by

- `TestASendKeepsCitationsAndIsOneAtATime`, against the fake: a page waits for the source it cites, two sends at once are one, and a page marked sensitive after it went is named.
- `web/app/test/waymarksMove.test.ts`: what the Memory screen says of each answer.
- `internal/wikijobs/move_test.go`, against the fake Waymarks: the counts before and after connecting, what goes and what is held and why, the citation carried, the withdrawn source left, the audit entries without a page's words, nothing sent twice, a changed page as a replacement, a sensitive page once its space is sensitive there, the built-in store untouched, and a Waymarks that is down.
- `internal/wikijobs/real_round_test.go`, `TestTheBuiltInStoreIsSentToARealWaymarks`, the same against a real Waymarks when asked to (decision [1070](decisions/1070-tests-meet-a-real-waymarks-only-when-asked-to.md)), reading back through Waymarks' own routes who added each source, and through Keystone's reader that the sensitive page is found as sensitive.
- `internal/knowledge/waymarks/send_test.go` and its twin on a real Waymarks: one text as a source, a replacement, and each refusal.

## Not here yet

- **Pages as Waymarks pages.** The crossing leaves filing to Waymarks' compile job. Until that job has run, what crossed is found by search as sources and is not in the catalog.
- **The other way.** Nothing brings a Waymarks wiki into the built-in store. Switching back reads the built-in store as it was left.
- **A Waymarks emptied or replaced at the same address.** What went is remembered by address, so a new instance at an old address is taken to hold it already. The same Waymarks at another address is sent everything once more.
- **A group name Waymarks cannot use** is held, not renamed. The person renames the group here, or the item is left behind.
