# Backing up a tenant and restoring it

A backup is one person's whole tenant in one file: chats, files, artifacts, settings, the audit log and their keys. It is sealed under a passphrase you choose. How it works is in [`docs/architecture/backup.md`](../architecture/backup.md).

Make one by hand when you want one: before an upgrade, and before moving machines. For every night, set it up once, as below.

## Every night, by itself

1. Sign in as the admin and open Backups, `/admin/backups`.
2. Name a folder that is there, on another disk or one that is copied elsewhere, and save.
3. Make the key, and put it in your password manager. It is shown once, and nothing opens these backups without it.

The first is made within a minute, and then one each night at 03:00. Fourteen days are kept. If a night fails, the page says why, and each person it touches is told.

To bring someone back from one, restore the file as below, and give the key where it says passphrase:

        pbpaste | go run ./tools/tenant restore <folder>/keystone-<tenant-id>-<time>.ksb

## Choose a passphrase and keep it

The passphrase is the only way into the backup. It is not stored anywhere, and nothing can open the file without it.

- Use at least 12 characters (the `backup.passphrase_min_length` setting). Four or five random words are good.
- Keep it in your password manager, next to where the backup file lives.
- Whoever has the file and the passphrase has the person's keys and chats, on any machine. Keep the file somewhere you trust, such as an encrypted drive or a cloud folder only you can open.

## Make a backup

From the repo's folder. The tenant id comes from `go run ./tools/tenant list`.

1. Copy the passphrase from your password manager.
2. Pipe it in, and name a file that is not there yet. A date in the name keeps backups apart:

        Get-Clipboard | go run ./tools/tenant backup <tenant-id> D:\Backups\keystone-<tenant-id>-2026-11-25.backup

   Or type it when asked; it shows on the screen as you type, and you are asked twice.

   The commands here are written for Windows. On macOS `pbpaste` stands where `Get-Clipboard` does, and a path is written the Mac's way:

        pbpaste | go run ./tools/tenant backup <tenant-id> ~/Backups/keystone-<tenant-id>-2026-11-25.backup

3. It prints the tenant, the number of files and secrets, and that the file was read back and is whole. The secrets are counted, never named.

The server can keep running while a backup is made. A backup never replaces a file: give a new name each time. If anything fails, no file is left.

To check a backup later, without changing anything:

    Get-Clipboard | go run ./tools/tenant restore --check D:\Backups\keystone-<tenant-id>-2026-11-25.backup

## Restore on another machine

1. On the new machine, get Keystone running once (`go run ./tools/rebuild`), then **stop the server**. It keeps the list of people in memory and would write it back without the restored person.
2. Copy the backup file over.
3. Copy the passphrase, and restore:

        Get-Clipboard | go run ./tools/tenant restore D:\Backups\keystone-<tenant-id>-2026-11-25.backup

   `--data <folder>` before `restore` restores into another data folder. On a machine with no key store, choose the key file as for `secret set` ([secrets runbook](secrets.md)):

        Get-Clipboard | go run ./tools/tenant --keeper file restore <file>

4. It prints the tenant and the number of secrets now under this machine's master key. Start the server and sign in as that person, with the password they had when the backup was made. Every session from before is ended.

The restored person has the same id. Their keys work at once: the backup's data key is wrapped again under this machine's key store (DPAPI on Windows, the login keychain on macOS), and `go run ./tools/tenant secret list <tenant-id>` lists them. Passkeys work only if Keystone is reached by the same host name as before; the password always does.

## Moving to another machine

A backup carries one person. An install is more than its people, and two Keystones must never act for one person at once: both would run their schedules, both would write to their mail and calendar, and whatever the old one wrote after the backup is lost. So the old machine's Keystone is stopped **before** the last backup is made, and stays stopped.

Written for a move from Windows to a Mac (P22-17); the other way round is the same with the other machine's commands. The Mac's scripts are in [start-on-macos.md](start-on-macos.md).

### 1. Get the new machine ready, with nobody's data

1. Check out the repo at the same commit as the old machine, or a newer one. A backup is refused by a Keystone that does not know its migrations.
2. Build it, `go build -o bin/keystone ./cmd/keystone`, and run `go run ./tools/verify` to see every check pass there. Leave `rebuild` out on a machine that will hold real people: it loads the test person, whose password is published. The first restore makes `data/`. If `data/` is there from a trial and holds only the test person, delete it first.
3. On a Mac, try the keychain once: [start-on-macos.md](start-on-macos.md), "The first start, and the keychain".
4. Do not start the server yet. If one is running, stop it: `tools/macos/release-keystone.sh --address <address> --stop-only`.

### 2. Write down what the backup does not carry

On the old machine, before anything is stopped. None of this is in a person's backup.

| What | Where it is | How it reaches the new machine |
| --- | --- | --- |
| The install's own settings and people's defaults | `settings` and `person_defaults` in `data/keystone.json`, plain text | Read them there, and set each again with `go run ./tools/tenant install set <key> <value>`. Leave out the ones that belong to the old machine: `server.address`, `server.also_address`, `encryption.backup_folder` when it is a full path. |
| Each person's email for Cloudflare Access | `emails` in `data/keystone.json` | `go run ./tools/tenant email <tenant-id> <email>` for each, after the restore. A restore never brings an address back. |
| Sign-in through Cloudflare Access | `signin.access`, `signin.access_team_domain`, `signin.access_audience` in `settings` | `go run ./tools/tenant access set <team-domain> <audience-tag>`, then `access on`: [cloudflare-access.md](cloudflare-access.md). They are the same on the new machine as long as the host name is. |
| The master key | The old machine's key store: Windows keeps it for the Windows account, and it cannot be taken out | It does not move, and does not need to. Each restore wraps the person's keys under the new machine's own. **Do not copy `keystone.json` across**: it names the old machine's keeper, and the new machine would refuse every secret. |
| Admin accounts | `data/admin/admin.db` | Make them again: `go run ./tools/admin add <name>`. Their passkeys are not moved. |
| The admin's search providers and shared connectors | `data/admin/search.db`, `data/admin/connectors.db`, with their keys and tokens in the install vault, `data/admin/secrets.bin` | Add them again from the admin's screens, or `go run ./tools/admin connector add`, with each key and token typed again. The install vault is sealed to the old machine and nothing moves it. |
| The shared services' counts | `data/admin/services.db` | Left behind. The counts start again. |
| The backups made before encryption | `data/backups/before-encryption/`, each with a `.key` file only the old machine can open | Left behind. If one is still wanted, read its passphrase on the old machine first: `go run ./tools/tenant encryption passphrase <file>`. |
| The tunnel | The tunnel program's own config on the old machine, and Cloudflare's dashboard | Yours to move: the host name must reach the new machine's address, and stop reaching the old one. Nothing in the repo holds it. |
| Starting at sign-in | The scheduled task on Windows, the launchd agent on a Mac | `install-watchdog` on the new machine, and remove it on the old one. |

These are inside each person's backup, and still point at the old machine:

| What | What to do after the restore |
| --- | --- |
| A model whose address is on the home network, such as the local model's gateway | When the model now runs on the same machine as Keystone, its address is this machine's own. Look with `go run ./tools/tenant model list <tenant-id>`; change an entry by removing it and adding it again with the new address ([adding-a-model.md](adding-a-model.md)). It is the person's own registry, in their data, never a file in the repo. |
| A model's `ca_cert` given as the path of a file | The file is not in the backup. Copy it to the new machine and add the entry again with the new path, or with the certificate's text in place of the path. |
| A connector that runs a program on the old machine | `go run ./tools/tenant connector list <tenant-id>`; install the program on the new machine and add the connector again with its path there. |
| The Google sign-in | It is carried and keeps working while Keystone is reached by the same host name. With a new host name, add the new redirect address to the Google client first ([google.md](google.md)). |
| Passkeys | They work only when Keystone is reached by the same host name, with `signin.passkey_rp_id` and `signin.passkey_origin` set as before. The password always works. |
| Next due times of schedules | Worked out on the old machine, by its time zone database. Open Scheduled and look at each: the Mac reads macOS's own database, which can be newer (decision 1027). Changing a schedule, or the person's time zone and back, works its next time out again. |

### 3. Stop the old machine, then back up

1. Stop the old machine's Keystone and hold it, so its watchdog does not start it again. On Windows: `release-keystone.ps1 -Address <address> -StopOnly`. Leave `bin\keystone.hold` in place.
2. Make a backup of each person, with the server stopped, so nothing is written after it: "Make a backup" above. Each has its own passphrase.
3. Check each file before it leaves the machine: `restore --check`.
4. Remove the old machine's watchdog (`install-watchdog.ps1 -Remove`, and the Startup shortcut if there is one), so a restart of that machine does not bring its Keystone back.

### 4. Restore on the new machine

1. Copy the backup files over.
2. With the new machine's server stopped, check each file there, then restore it:

        pbpaste | go run ./tools/tenant restore --check <file>
        pbpaste | go run ./tools/tenant restore <file>

3. Set again what step 2 listed.

### 5. Start, and check the move worked

1. `tools/macos/start-keystone.sh --address <address>`, delete `bin/keystone.hold`, then `tools/macos/install-watchdog.sh --address <address>`.
2. `go run ./tools/smoke -address <address>` passes.
3. `go run ./tools/tenant encryption status` shows each person encrypted, and `go run ./tools/tenant secret list <tenant-id>` lists each person's keys by name.
4. Sign in as each person with the password they had. Open an old chat. Send one message to the local model and one to a hosted one. Open Scheduled and look at the next times. Open Settings, Connectors and check Google and Waymarks.
5. Move the tunnel to the new machine's address, and reach Keystone by its host name.
6. Only now is the old machine's copy spare. Keep its `data` folder, untouched and never started, until the new machine has been used for a week.

If the move fails before the tunnel is moved, nothing is lost: remove the hold on the old machine and start it again, and it is as it was. After people have written on the new machine, going back loses what they wrote there.

## Restore over a tenant that is there

A restore refuses a person who is already on the install, and says so. To go back to the backup, which loses everything that person did since it was made:

1. Stop the server. On Windows the restore cannot move the person's folder while the server has it open.
2. Make a backup of the person as they are now, in case.
3. Restore with `--replace`:

        Get-Clipboard | go run ./tools/tenant restore --replace D:\Backups\keystone-<tenant-id>-2026-11-25.backup

If anything fails, the person is left as they were.

## The backups made before encryption

The first time the server starts with encryption at rest on (`encryption.at_rest`, on by default), it encrypts each person who is still plain, and writes a backup of each just before, to `data/backups/before-encryption/` (the `encryption.backup_folder` setting). Each backup has a `.key` file beside it holding its passphrase, wrapped by this install's master key: only this install, on this machine, under this account (the Windows account, or on a Mac the login keychain's), can read it.

To bring a person back as they were before they were encrypted, with the server stopped:

```
go run ./tools/tenant encryption passphrase data/backups/before-encryption/<file>.keystone-backup | go run ./tools/tenant restore --replace data/backups/before-encryption/<file>.keystone-backup
```

They come back plain. With `encryption.at_rest` still on, the next start encrypts them again, with a new backup; switch it off first to keep them plain.

These backups hold everything the person had. Once the encrypted install has worked for a while, a week of use, delete the folder. `go run ./tools/tenant encryption status` shows who is encrypted.

## When it says no

| Message | What to do |
| --- | --- |
| the passphrase does not open this backup | Check the passphrase, and that it was copied whole. A space at either end counts. |
| it is opened by its private key | The file is a nightly one. Give the key from the Backups page, which begins with `ksb-private-`. |
| the backup is damaged | The file changed after it was written, or was cut short in a copy. Copy it again, or use an older backup. |
| made by a newer Keystone / has migration … which this binary does not know | Update this checkout, then restore again. |
| is already on this install | See "Restore over a tenant that is there". |
| its folder could not be moved aside | Stop the server and restore again. |
| secrets.bin was refused (during a backup) | This install cannot open the person's keys, for example after a change of Windows account. Follow "After a restore, or on another machine" in the [secrets runbook](secrets.md), store the keys again, and back up then. |

A backup or a restore that was killed partway can leave a folder whose name starts with `.backup-` in the data folder, or with `.<tenant-id>.restore-` in `data/tenants/`. Nothing reads them, and they can be removed once nothing is running.
