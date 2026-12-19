# 1038. An export is every page, in the shape the import reads, and is not encrypted

December 19, 2026 · decided in P6-13

## The question

Decision 0060 left the built-in store as rows in a database, with Markdown "exported and imported on request". P6-09 built the import. A person can now put their memory into Keystone and cannot take it out. What does an export hold, in what shape, and how is it kept safe?

## The decision

**The shape is the one the import reads.** A zip of Markdown files, each with its title and opening line between two lines of three hyphens, in folders named for the groups. Keystone reads back what it writes.

**Every page is written, from every space, sensitive ones too.** A page that could not be read back to where it was is left out and counted.

**Each file says its page's kind, and the import now reads a kind.** Only one plain word is written or read.

**The file is not encrypted.** The screen and the command say so in the same breath as they hand it over. The command writes it readable by its owner alone, and never over a file that is there.

**Labels and sources are not written.**

## Why

- One shape means one reader to keep right. It is also the shape the owner's other assistant exports and reads, so a person can move both ways.
- Fixed rule 3 is about what reaches a model. An export reaches the person. Leaving their private groups out of their own backup would make it a backup of the part that matters least.
- Without the kind in the file, a page compiled into the `memory` space as a topic came back with no kind. The folder says a kind only for the four known groups.
- Encrypting the zip means a password the person must keep and Keystone must ask for on the way back in. The common use is a backup or a move to another assistant, which cannot read an encrypted file. Saying plainly that it is not encrypted is honest; a weak zip password would not be.
- A label is a statement about one install's models. On another install the person says again what is private (decision 1035).

## What it costs

- **The file is private and plain.** Where it is kept is the person's care. Keystone's own backups, which are encrypted, are still the way to keep an install safe.
- **Facts no page cites yet are not in it.** They become pages when the compile job runs.
- **Two small things do not come back exactly:** a title that is all lower-case with hyphens is made a title again, and a first paragraph that ran over several lines comes back on one.
- **The import reads a kind from any export.** It is held to one plain word of forty characters, and a kind says nothing about who may read a page.
