# 1030. A person is renamed and removed from the command line; a removal takes the entry first, and is asked for twice

December 18, 2026 · decided in P22-17, on the owner's ask

## The question

A person added with the wrong name could not be put right: there was no command to rename a person or to remove one (P15-02 left removing to the command line, and nothing built it). The owner asked for both. A removal deletes everything a person has, and `keystone.json` and the person's folder cannot be changed in one step. In what order is a person taken away, what stops the wrong person being removed, and what happens when a server that should have been stopped still holds them?

## The decision

**`go run ./tools/tenant rename <tenant-id> <new name>`** changes the label in `keystone.json` and nothing else (`Install.Rename`). The id, the folder and the email stay.

**`go run ./tools/tenant remove <tenant-id>`** removes nothing. It says who that is, when they were added and how much their folder holds, and prints the command that removes them, which gives their name as well: `remove <tenant-id> <their name>`. A name that is not theirs, letter for letter, removes nothing.

**`Install.Remove` takes the entry first and the folder second:**

1. The person's entry and their email are taken out of `keystone.json`, and the file is saved.
2. Their folder is renamed to `tenants/.<tenant-id>.removed-<random>`, in one step. If that is refused, as Windows refuses it while a program has the folder open, the entry is put back and nothing was removed.
3. The folder that was moved aside is deleted. If that fails, the command names it; nothing reads it.

A removal cut short between 1 and 2 leaves a folder the list does not name. Nothing opens it, the install opens, and `remove <tenant-id> <tenant-id>`, the id twice, deletes it (`Install.RemoveLeftover`, which refuses a person who is on the list).

**It needs no key and reads nothing of the person's.** Adding, renaming and removing a plain person never ask the keeper, so on a new install none of them touches the machine's key store.

**It leaves the backups**, wherever they were written, and what the admin keeps for the person, such as a search provider, which is listed as for a person who is gone (decision 0913). The command says so.

**Both commands are run with the server stopped**, as decision 0704 already said of a removal. One thing is changed so that forgetting is not a disaster: a save of `keystone.json` first drops from the list in memory each person the file no longer lists **and** whose folder is gone. Before, a running server's next save wrote a removed person back on the list with no folder, and the install then refused to open. A person the file still lists is kept whatever has happened to their folder, so real damage is as loud as before. This narrows decision 0704's "a person the process holds is never removed by the merge".

## Why

- A name on the list with no folder stops the install from opening, for everyone. A folder with no name on the list harms nobody. So the step that can be cut short leaves the second.
- Giving the person's name is a check a wrong id cannot pass, with no flag to learn, and the first run shows the name to give.
- Needing no key means a person whose keys can no longer be opened can still be removed, once the install itself opens.
- Deleting a backup because the person it holds was removed would take away the one way back from a mistake.

## What it costs

- A server left running while a person is removed keeps serving its copy of the list until it is started again: it shows the removed person at sign-in, and their requests fail. A rename is not seen by it either, and its next save writes the old name back.
- An install that does not open cannot remove anyone: the command opens the install first, and a sealed person whose keys are refused stops that.
- Backups of a removed person stay until someone deletes them by hand.
- No log records a removal: the person's own log goes with them, and the command line writes none of the admin's.
