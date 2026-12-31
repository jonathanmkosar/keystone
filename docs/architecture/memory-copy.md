# A copy of a whole memory

Files: `internal/memfile` (the file), `internal/knowledge/portable` (what is in it), `internal/turn/memorycopy.go` (the routes), `web/app/src/MemoryCopy.tsx`

One file holds everything Keystone remembers for a person, to keep or to move with: to another Keystone, to another knowledge store, or to another assistant. This is P28-01. Decision [1124](decisions/1124-a-memory-travels-sealed-in-an-open-format.md) says what was weighed.

It is not the export of [memory-pages.md](memory-pages.md), which is the pages alone, as Markdown to read. That one stays.

## What is in it

The format is Portable Memory 1.2 ([its specification](https://github.com/MacPaw/portable-memory/blob/main/Spec/portable-memory-spec.md), MIT): a folder of plain files, a manifest and checksums.

| Keystone's | Record | Carried |
| --- | --- | --- |
| A space | `context` | Its name, and whether it is sensitive |
| A page | `resource` and one `chunk` | Its place, title, kind, words to the letter, the sources it cites, when it changed |
| A source | `episode` | Its name, origin, date and words to the letter, and the facts Keystone kept in it |
| A fact of the ledger | `fact` | From when it was so, until when, what replaced it, what says the same, and whether it was said in a chat or in mail |
| The profile | `core` | Its words |

What the format has no place for is in one field, `x-keystone`. Readers of the format leave such a field be.

**An id is made from what a thing is**: a source's from its words, a page's from its place. So the same thing has the same id in every copy, and a copy brought in twice changes nothing.

**Not in it:** what the person asked to forget, page vectors, which are made again, and the label of a space that holds nothing. A store that does not list its sources, as Waymarks does not, gives the ones its pages cite and the ones Keystone put there.

## Sealed, or open

| Form | Name | Opened by |
| --- | --- | --- |
| Sealed | `keystone-memory-<day>.ksmem` | Its passphrase. It is sealed as a backup is (`internal/backup`): PBKDF2 and AES-256-GCM, with `backup.passphrase_rounds` and `backup.passphrase_min_length` |
| Open | `keystone-memory-<day>.mem.zip` | Anything that reads the format |

Nothing keeps the passphrase, and no log has it.

## Bringing one in

A copy is checked against its manifest and checksums first, and is taken whole or not at all: a changed, missing or unlisted file refuses it. Then:

- **Nothing here is removed.** A page that is newer here stays and is counted as kept. A profile that is here stays.
- **What was corrected or forgotten here stays so.** `memory_brought` keeps what came with a copy, and `memory_passes` what the memory pass kept. An older copy does not bring either back.
- **What came in can be corrected and forgotten** on the Memory screen, as any other fact.
- **Fixed rule 3.** A space the copy marks sensitive is marked so here before anything goes in. A store that labels its own spaces, as Waymarks does, takes a sensitive thing only into a space that is sensitive there. The rest is held back and said.
- **Another assistant's file** brings its memories as facts into the group "brought in". What it marks as anything but low, and what has no mark, goes to "brought in, private", which is sensitive. What it deleted does not come. Records Keystone has nothing for are named and left.

If a store fails halfway, bringing the copy in again finishes it.

## Routes

| Route | Does |
| --- | --- |
| `POST /memory/copy` | The file, from `passphrase`, or `open` for one not sealed. 409 `nothing_kept` with nothing to copy |
| `POST /memory/copy/in` | Brings in a sealed file, as `file` (base64) and `passphrase`. 403 `wrong_passphrase` |
| `POST /memory/import` | Takes an open copy too. A zip with a manifest is one |

`knowledge.memory_copy_max_mb` (64) is the largest file taken. It is also the most `POST /memory/import` takes; before, that was the size of any request, one megabyte.

## Tested

`go test ./internal/memfile ./internal/knowledge/portable`: a memory with one of everything is copied to another person and copied again, and every record is the same. The writer was held to the format's 26 test vectors and read its 1.2 sample, once and by hand. The format's own tool was not run.
