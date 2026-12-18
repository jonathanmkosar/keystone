# 1026. On macOS a sealed database syncs with a barrier, and with a full flush only when SQLite asks for one

December 18, 2026 · decided in P22-17, the first run of every check on a Mac

## The question

A sealed database keeps a rollback journal and `synchronous=full` (decision 0660), so each commit syncs several times. The VFS synced with Go's `os.File.Sync`. On Windows that is `FlushFileBuffers`. On macOS it is `F_FULLFSYNC`, which waits until the drive has written everything in its cache.

On the Mac mini (Apple silicon, the built-in drive, APFS) one such sync took about 3 ms. The load test's small profile streamed a reply, the first words to the last, in 2.4 s against its budget of 1 s, and in 6.2 s against 1.5 s with every person sending at once. It did so alone on the machine. Everything else was inside its budget. On Windows 11 the same measure is about 490 ms.

Measured on that drive, 100 writes of one block, each followed by a sync:

| Sync | Each |
| --- | --- |
| `fsync` | about 0.04 ms |
| `F_BARRIERFSYNC` | about 0.28 ms |
| `F_FULLFSYNC`, which is `os.File.Sync` | about 3 ms |

## The options weighed

1. **Leave it, and let the check fail on a Mac.** The budget is a standing check and is not loosened.
2. **`fsync` alone**, which is what SQLite's own code does on macOS unless `PRAGMA fullfsync` is on. The bytes are handed to the drive, which may write them in another order, so a power cut could leave the database written and the journal not.
3. **`F_BARRIERFSYNC`**: what was written before the barrier reaches the disk before anything written after it. That is the order a rollback journal rests on. It does not wait for the drive's cache to empty.
4. **A full flush on every sync, and fewer syncs**: the write-ahead log, or streamed events gathered into fewer commits. Either changes how every lane uses the database (decision 0660 says why the write-ahead log is out).

## The decision

**Option 3, and SQLite says when it wants more.** `internal/atrest` has `syncFile`, one file for macOS and one for every other system.

- On macOS an ordinary sync is `F_BARRIERFSYNC`. A sync SQLite marks as full, which it does only where `PRAGMA fullfsync` is on, is `F_FULLFSYNC`. A file system with no barrier gets the full flush: never less than was asked for.
- On every other system nothing changes: `os.File.Sync`, whatever SQLite asked.
- Only the sealed database and its journal go through `syncFile`. A backup, a vault and a person being sealed still use `os.File.Sync`, the full flush: they are written rarely and whole.

With it, on the Mac mini: the reply streams in about 340 ms for one person and about 430 ms for everyone at once. No budget changed.

## Why

- The order is what keeps a database whole after a power cut, and the barrier keeps the order: the system's manual for `fcntl` says what was synced before the barrier is "guaranteed to be persisted before any other I/O that would follow the barrier", and that nothing may be assumed about what has reached the disk when it returns. That is more than SQLite itself asks of macOS.
- The check stays as it was. The cost was a property of one system call, and the code is where that belongs.
- SQLite already has the word for "wait for the drive", and the VFS now listens to it.

## What it costs

- **After a power cut on the Mac, the last moments may be missing.** A commit Keystone reported as done may not have left the drive's cache: the last words of a reply, an audit entry, a setting. The database opens whole, at a moment shortly before the cut. A Mac mini has no battery, so this can happen. On Windows nothing changed.
- **Fixed rule 4** (every call recorded) is kept as on any machine: the record is written in the same commit as before. What a power cut may take is the newest commits, records and what they record alike.
- **There is no setting for the full flush yet.** A person who wants every commit forced to the disk, at about 3 ms a sync and a reply that streams in over two seconds on this drive, has no switch: the sealed database would need `PRAGMA fullfsync` from an install setting passed in by the server and the tools, since the tenant package reads no setting. It is a question for the owner in `docs/plan/STATE.md`.
