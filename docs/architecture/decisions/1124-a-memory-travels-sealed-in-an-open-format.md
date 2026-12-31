# 1124: A memory travels sealed, in an open format

December 30, 2026. P28-01. [memory-copy.md](../memory-copy.md) has the rules. It adds to decision [1038](1038-an-export-is-every-page-in-the-shape-the-import-reads-and-is-not-encrypted.md), whose export of pages stays.

| Choice | Taken | Instead of |
| --- | --- | --- |
| The format | Portable Memory 1.2, written in Keystone's own Go | A format of Keystone's own, which nobody else reads |
| The seal | A passphrase, as a backup has | The person's data key, which never leaves this machine, so the file would open nowhere else |
| Unsealed | Offered, one step further away, and it says so | Leaving it out: another assistant cannot open a seal |
| A newer page here | Stays | The copy's wins, as in the Markdown import. A copy may be months old |
| A deletion in someone's file | Keeps its own records out, and takes nothing out here | What the format asks, that it also deletes here. A file from outside must not be able to erase a memory |
| No mark, or one not known | Sensitive | Normal. It would let a hosted model read what nobody said it may |

**The conformance level written is L0**, a valid bundle. Keystone keeps the import rules of L1, but not to the letter: it does not carry another assistant's own fields on to a third.

**What was forgotten leaves no tombstone.** The format would carry one. Keystone keeps no word of a forgotten fact, and an id made from the words is a trace of them.
