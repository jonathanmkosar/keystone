# Tenants

Folder: `internal/tenant`

A tenant is one person. This part holds the install's list of tenants and the handle that reaches one tenant's data. Decision [0003](decisions/0003-sqlite-per-tenant.md) says why each tenant has its own database.

## The data folder

```
data/
  keystone.json          the tenant registry, and later the install's other settings
  tenants/<tenant-id>/
    keystone.db          the tenant's database
    watch.db             what Keystone gathers by itself, made when first needed
    files/               uploads and attachments
    artifacts/           artifact versions
```

The data folder is the `data.dir` setting. A relative folder is read from the repo root. `keystone.json` is written to a temporary file and renamed into place, so a crash never leaves half a registry. Fields this part does not know are kept when it saves.

`keystone.json` also holds the install's own setting values (P15-03): `settings`, for install settings, and `person_defaults`, for the default each person's own setting starts from, each an object of key to value as text. `Install.InstallValues(field)` reads one from disk; `Install.ChangeInstallValues(field, change)` reads the file again, changes only that object, keeps every other field another program wrote, and saves. This part reads no setting: `internal/installsettings` says what the values mean ([admin-settings.md](admin-settings.md), decision [0710](decisions/0710-install-values-are-kept-in-keystone-json.md)).

Since P2-06 it also holds each person's email, in `emails`: an object of tenant id to address, used to find the person a verified Cloudflare Access token names ([access.md](access.md), decision [1002](decisions/1002-a-persons-email-is-kept-in-keystone-json-one-person-to-an-address.md)). It is in `email.go`.

- `CleanEmail(text)` trims an address, puts it in lower case, and refuses what is plainly not one.
- `Install.SetEmail(id, email)` gives a person an address, or with an empty one takes it away. An address another person has is `ErrEmailTaken`.
- `Install.ByEmail(email)` finds the one person with an address. It finds nobody when two people have it, which only editing the file by hand can cause, and nobody for an address kept under an id that is no longer a person.
- `Install.Emails()` is the whole list, for the command.

All three read the file each time, so an address set from the command line is seen by a running server at the next sign-in, and a save by the server keeps an address another program set. An email is not part of a person's entry and is not in a backup: a restore never brings an old address back.

`data/admin/` is the install's own folder, beside `tenants/`, for what belongs to no one person: the install's search providers in `search.db` and the install vault `secrets.bin` (P7-06, [web-search.md](web-search.md)), and the admin accounts' `admin.db` (P15-01). `Install.AdminFolder()` gives its path and makes nothing; a part makes the folder when it first writes there. `Install.InstallVault()` gives the install vault, opened with the install's keeper.

## Tenant ids

An id is sixteen random hex characters. A handle is opened by id, and only for an id in the registry. Anything else, such as `..` or a path, is refused before any folder is touched.

## The store handle

`Install.Store(id)` returns a `Store` for one tenant. It holds that tenant's database and its `files/` and `artifacts/` folders as `os.Root` values, which refuse any path that leaves the folder. A handle has no way to name another tenant.

Each database records its tenant id in `tenant_meta`. Opening a database whose id is not the folder's id is refused, so a file copied from one tenant's folder to another's cannot be read as the wrong person's.

The connection settings follow Waymarks: write-ahead log, a five-second wait when the file is busy, foreign keys on, one connection, and write transactions that take the lock at once.

## The second file

`Store.Watch()` opens `watch.db`, the person's second database (P22-02, decision [1108](decisions/1108-what-keystone-gathers-by-itself-is-in-a-second-sealed-file.md)), makes it the first time, and closes it with the store. Its migrations are in `internal/tenant/watch_migrations/`. `Store.HasWatch()` says whether there is one and makes none. It is not opened with the store, so a damaged one does not keep the person's chats shut.

## Work for every person

`Install.Each(ctx, walk, work)` opens each person's store in turn, gives it to `work` and closes it (decision [1109](decisions/1109-work-for-every-person-goes-through-one-walk.md)). `Walk.Held` says whether the person's pause switch holds the work, and has no default. A person whose work fails or panics is in the log, and the next is come to. `verify` refuses a new loop over people that does not use it.

## Migrations

Migrations are SQL files in `internal/tenant/migrations/`, named by date and time: `20261124T180000_tenant_core.sql`. They are applied in name order, each in its own transaction, and recorded by name in `schema_migrations`. They move forward only.

PARALLEL.md asks for date-and-time names so two lanes can add migrations at once. Because of that, a migration with an earlier name than one already applied still runs. A database that holds a migration this binary does not know is refused, with a message to use a newer binary.

A lane adds a table by adding a file. A shipped file is never edited.

## Backup and restore

`Install.Backup` writes one tenant to one file sealed under a passphrase, and `Install.Restore` brings it into a data folder, on this machine or another, with its keys under that install's keeper. A restore refuses a tenant that is already there unless told to replace it, checks the whole file before it writes anything, builds the tenant in a folder beside the others and renames it into place. `openStore` opens that folder as a store before it is in the registry. The code is in `internal/tenant/backup.go`, and the file's format in `internal/backup`. See [backup.md](backup.md).

## Encryption at rest

Since P15-06 a tenant's folder can be sealed: `seal.json` says so, the database is opened through `internal/atrest`'s VFS with a rollback journal in place of the write-ahead log, and `Store.FilesFolder()` and `Store.ArtifactsFolder()` seal and name the files the lanes keep. `Install.EncryptAtRest` takes the `encryption.*` settings from the server, `Install.Create` seals a new tenant, `Install.SealAll` seals the plain ones at the server's start, and `Open` finishes or undoes a sealing a stop cut short (`Install.recover`) before it opens any tenant. A folder whose database and `seal.json` disagree is refused. `Store.Sealed` says which a store is. See [encryption.md](encryption.md).

```
data/
  backups/before-encryption/   one backup per person, made just before they were sealed, and its .key
  tenants/<tenant-id>/
    seal.json                  the folder is sealed (no key in it)
    keystone.db                sealed page by page
    keystone.db-journal        its rollback journal, sealed
    secrets.bin                as before
    files/<keyed name>         sealed
    artifacts/<keyed name>/…   sealed
  tenants/.<tenant-id>.sealing/  only while a person is being sealed
  tenants/.<tenant-id>.plain/    only between the trade of places and the end of it
```

## No admin mark

The first pass of P15-01 kept an admin mark on each tenant in `keystone.json`. Since the owner answered A1, an admin is a separate account in `data/admin/admin.db` ([admin.md](admin.md), decision [0650](decisions/0650-an-admin-is-a-separate-account-in-its-own-database.md)), and the mark is gone: `Tenant` has no `Admin` field, and `SetAdmin`, `IsAdmin` and `Marks` are removed. A `keystone.json` that still holds `"admin"` on a tenant loads, and the next save drops it (decision [0653](decisions/0653-the-mark-and-the-step-up-are-taken-back-by-a-forward-migration.md)). `Install.Dir()` returns the data folder, where the admin database lives beside `tenants/`.

## The command

`go run ./tools/tenant add "Name"` adds a tenant and prints its id. `go run ./tools/tenant list` lists them. `go run ./tools/tenant email <tenant-id> [<email>]` sets or takes away a person's email. `go run ./tools/tenant rename <tenant-id> <new name>` changes a person's name, and `go run ./tools/tenant remove <tenant-id> <their name>` removes them for good; both are below. Admin accounts are made with `go run ./tools/admin`. See [tools.md](tools.md).

## Renaming and removing a person

Decision [1030](decisions/1030-a-person-is-removed-from-the-command-line-entry-first-and-asked-for-twice.md). Both are in `internal/tenant/remove.go`, are run from the command line only, and are run with the server stopped.

`Install.Rename(id, name)` changes the name in `keystone.json`, checked as a new person's name is. Nothing else holds the name: the id, the folder, the email and the person's own database are as they were.

`Install.Remove(id)` takes a person off the install for good:

1. Their entry and their email leave `keystone.json`.
2. Their folder is renamed to `tenants/.<tenant-id>.removed-<random>`. If the rename is refused, the entry is put back and nothing was removed.
3. That folder is deleted. One that cannot be deleted is named in the result; nothing reads it.

It asks the keeper for nothing and opens nothing of the person's. It leaves their backups, and what the admin keeps for them (decision [0913](decisions/0913-a-provider-for-a-person-who-is-gone-is-listed-and-removed-by-the-admin.md)).

A removal cut short after step 1 leaves a folder the list does not name. The install opens and nothing serves the folder. `Install.RemoveLeftover(id)` deletes it, and refuses a person who is on the list.

The command asks twice. `remove <tenant-id>` says who that is and what their folder holds, and removes nothing. `remove <tenant-id> <their name>` removes them, when the name is theirs letter for letter. For a leftover folder the id is given twice.

Every save of `keystone.json` first takes off the list in memory each person the file no longer lists and whose folder is gone (`dropRemoved`, called by `mergeFromDisk`). So a server that was left running while a person was removed does not write them back, which would leave a name with no folder and an install that does not open. A person the file still lists is kept even when their folder is gone.
