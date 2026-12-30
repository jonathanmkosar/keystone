# 1108: What Keystone gathers by itself is in a second sealed file

December 30, 2026.

## The question

Where do a person's signals, goals, promises, briefs and problems live?

## The choice

**In `watch.db`, a second database in the person's own folder**, sealed by the same VFS under the same keys as `keystone.db`. Keystone seals a whole file under one key, so a key that opens less than everything (P29) needs a file of its own to open. Backup, restore, the first sealing, and the isolation drill take both.

**It is made when something first asks for it, and is not opened with the person's store.** A person who has no brief has no file. One that is damaged stops the brief, and not the person's chats.

**It has migrations of its own**, in `internal/tenant/watch_migrations/`, and notes whose it is. The first database put in its place is refused, since its migrations are not these.

**A backup's version stays as it was.** The manifest names the second file's migrations. An earlier Keystone restores the file and does not read it, which loses nothing.

## What it costs

- One transaction cannot cover both files. What must agree is written to `watch.db` alone, and points at the other by id.
- A second file to open, and a second lock, for each person who has one.
