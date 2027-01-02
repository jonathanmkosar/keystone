# Starting Keystone on macOS at sign-in, and again when it stops

The scripts in `tools/macos/` do on a Mac what the ones in `tools/windows/` do on Windows ([start-at-sign-in.md](start-at-sign-in.md)): start Keystone in the background, start it again when it stops, and release a new build beside the live one. They were written and tried on a Mac mini with Apple silicon (P22-17).

`tools/macos/start-keystone.sh` starts Keystone in the background unless something already listens on its address. A Keystone of this checkout that listens on the same port at another address only is stopped and started again on the right one (written to `restarts.log`); anything else on the port is left. It runs this checkout's live build, the slot `bin/live.txt` names (`bin/a/keystone` or `bin/b/keystone`; `bin/keystone` in a checkout that has never been released), with the checkout as its folder, so the data folder is the checkout's `data/`. The server's output goes to `~/Library/Logs/Keystone`, keeping the newest ten runs.

## What the Mac needs

- Go 1.26 or later and git. With Homebrew: `brew install go`.
- The checkout in a folder macOS does not guard, such as `~/keystone`, where it was tried. macOS asks before a background program reads Desktop, Documents or Downloads, and nobody is there to answer.

## The first start, and the keychain

    go run ./tools/rebuild
    tools/macos/start-keystone.sh --address 127.0.0.1:9080

`rebuild` builds `bin/keystone`, makes `data/`, loads the test person and runs every check, which takes a few minutes. The first start then encrypts each person on disk, and for that it needs the install master key.

On macOS the master key is kept in **your login keychain**, as the password item `keystone`, account `install-master-key` ([secrets.md](../architecture/secrets.md)). Keystone makes it the first time it needs it and reads it through the system's own `/usr/bin/security`. There is one for your macOS account, whichever data folder is used.

**The first use, on the Mac mini, December 18, 2026.** The owner ran the keeper's own tests in a Terminal window, on a Mac whose keychain held no master key yet:

    KEYSTONE_TEST_KEYCHAIN=1 go test ./internal/secrets -run Keychain -v

Both passed, `TestKeychainKeeper` in 0.07 s and `TestAVaultUnderTheKeychain` in 0.04 s, so nothing waited for an answer: macOS let `security` make the item and read it back without asking. The run made the master key, and it is the one this Mac's Keystone uses from now on.

**The first server on it, the same day.** Keystone was started on a new install with one person, from a session of the signed-in person with the keychain open. It recorded `keychain` as the install's keeper in `keystone.json`, encrypted the person after a backup, and was listening in under a second. Nothing asked for an answer.

On another Mac, run the same line once before the first start. It makes the master key if there is none, wraps and unwraps an invented key with it, and stores and reads an invented secret in a temporary folder. It never prints, replaces or removes the key. If macOS asks whether `security` may use the keychain, the answer is yours to give.

Two things follow from where the key is:

- **The keychain opens when you sign in at the screen**, and not before. A Keystone started with nobody signed in could not read its master key. That does not happen with the watchdog below, which runs only for the signed-in person.
- **The key does not leave this Mac.** A copy of `data/` on another machine does not open. A person moves with a backup: [backup-and-restore.md](backup-and-restore.md), "Moving to another machine".

A Mac with no screen sign-in at all can keep the master key in a file instead, which is weaker: [secrets.md](secrets.md), "A machine with no key store". The file is `~/Library/Application Support/keystone/master.key`.

## A new install, with no move

For a Mac that starts with nobody's data: no backup is carried over, and each person is made here. The owner chose this for the Mac mini on December 18, 2026. Every command is run in a Terminal window on the Mac, in the checkout.

1. Build it. Leave `rebuild` out: it loads the test person, whose password is published.

       go build -o bin/keystone ./cmd/keystone

2. Add each person, and give each a password of at least 12 characters ([adding-a-tenant.md](adding-a-tenant.md)). The password is typed, never given as an argument:

       go run ./tools/tenant add "Their Name"
       go run ./tools/tenant password <tenant-id>

   The first command makes `data/`, which git ignores, and prints the person's id. The person is plain on disk until the first start, which encrypts them.
   A name typed wrong is put right with `go run ./tools/tenant rename <tenant-id> "Their Name"`, and a person added by mistake is taken away with `go run ./tools/tenant remove <tenant-id>`, which says what to run next ([adding-a-tenant.md](adding-a-tenant.md)).
3. Give each person a model ([adding-a-model.md](adding-a-model.md)). On a Mac the key is piped from the clipboard:

       pbpaste | go run ./tools/tenant secret set <tenant-id> provider.one
       go run ./tools/tenant model add <tenant-id> entry.json

   Storing a key reads the master key from the login keychain, as the first start does, so both are done signed in at the Mac's own screen.
4. Start it, and sign in at `http://127.0.0.1:9080` as each person:

       tools/macos/start-keystone.sh --address 127.0.0.1:9080

5. Register the watchdog: "Set it up" below.
6. Check it:

       go run ./tools/smoke -address 127.0.0.1:9080
       go run ./tools/tenant encryption status

The rest is set again by hand, as on any new install: an admin account (`go run ./tools/admin add <name>`), the install's own settings (`go run ./tools/tenant install set <key> <value>`), sign-in through Cloudflare Access ([cloudflare-access.md](cloudflare-access.md)), Google ([google.md](google.md)), and the tunnel, whose host name must reach this Mac's address ("The tunnel" below).

**If another machine ran Keystone for the same person**, stop it and remove its watchdog before this one is given their Google sign-in, their schedules or the tunnel. Two Keystones must never act for one person at once: both would run the schedules and both would write to the mail and the calendar. The other machine's `data` folder can be kept, never started, for as long as its chats may still be wanted; they come across later only by a backup and a restore into an install that does not have that person yet ([backup-and-restore.md](backup-and-restore.md)).

Tried on the Mac mini on December 18, 2026 with an invented person, in a data folder of its own and with the master key in a file, not the keychain: the person was added and given a password, the server's first start encrypted them, a wrong password was refused and the right one signed in, the live smoke test passed 5 of 5, and a key was stored and listed by name.

## Set it up

Register the watchdog, once, in a Terminal window on the Mac itself:

    tools/macos/install-watchdog.sh --address 127.0.0.1:9080

It writes a launchd agent, `local.keystone.watchdog`, to `~/Library/LaunchAgents`, and loads it for the signed-in person. At sign-in, and every two minutes after, it runs `start-keystone.sh --watch`, which starts Keystone only when nothing listens on the address. A server that stops on its own is back within two minutes, and each such start is a line in `~/Library/Logs/Keystone/restarts.log`. It needs no password and no `sudo`. macOS may show a notice that a background item was added.

The address is the one the tunnel sends the domain to; without `--address` the scripts use Keystone's own default, `127.0.0.1:7900`. `--every-minutes` changes the two minutes. The agent's file holds this install's address and this checkout's folder, which is why it is written outside the checkout and not kept in the repo.

Tried on the Mac mini with the test person: a server stopped with `kill -9` was listening again 105 seconds later, and a server that was not running was started one second after the agent was loaded.

## The tunnel

For a host name on Cloudflare that should reach this Mac's Keystone. Keystone gets a tunnel of its own: a named tunnel, a file with one rule, and a launchd agent that runs `cloudflared` for the signed-in person (decision [1031](../architecture/decisions/1031-on-a-mac-keystone-has-a-tunnel-of-its-own-and-the-host-name-moves-in-a-step-of-its-own.md)). It needs `cloudflared` on the Mac (`brew install cloudflared`), and the Mac signed in to Cloudflare for tunnels once, with the host name's domain chosen in the browser: `cloudflared tunnel login`. That click is yours.

Two steps. The first changes nothing anyone can see:

    tools/macos/install-tunnel.sh --host <host-name> --address 127.0.0.1:9080 --tunnel <name>

It makes the tunnel if there is none of that name, writes `~/.cloudflared/<name>.yml` with one rule that sends the host name to the address and answers 404 to anything else, has `cloudflared` check the rules, registers the agent `local.keystone.tunnel`, and waits until Cloudflare lists the tunnel as connected. The host name still goes where it went.

The second is the moment people reach this Mac:

    tools/macos/install-tunnel.sh --host <host-name> --address 127.0.0.1:9080 --tunnel <name> --route-dns

It points the host name's DNS record at this tunnel, replacing the record that was there, and then asks the host once with no session and says what answered: Cloudflare Access's sign-in, or something else. If it is something else, Keystone's sign-in card is open to the internet, and the Access application for the host is the thing to check.

- **The name.** A tunnel's credentials stay on the machine that made it. If another machine has a tunnel of the name you give, the script says so and changes nothing: give this Mac another name. Without `--tunnel` the name is `keystone`.
- **A second lock.** `--access-team <team> --access-aud <audience-tag>`, given together on both steps, make `cloudflared` itself refuse a request that has not passed that Cloudflare Access application, before Keystone sees it. The two values are the ones in [cloudflare-access.md](cloudflare-access.md), step 1; the team is the first part of the team domain. With this on, a path opened to everyone by a bypass rule in Access, such as a share link, is refused at the Mac: take the two options off and run the first step again to let it through.
- **Pointing it back.** The other machine's tunnel is untouched and still in the Cloudflare account. From any machine signed in to Cloudflare for tunnels, `cloudflared tunnel route dns --overwrite-dns <the other tunnel's name> <host-name>` sends the host name there again.
- **Another tunnel on the same Mac**, with its own file and its own agent, is not touched. Keystone's rule is not added to another program's tunnel file, because that program may write its file again.
- `--config-only` writes and checks the file and starts nothing. `--remove` takes the agent away and leaves the tunnel, its file, its credentials and the DNS record.

This is separate from signing people in through Cloudflare Access with no sign-in card ([cloudflare-access.md](cloudflare-access.md)), which is off until switched on.

Done on the Mac mini on December 18, 2026, for the owner's host name, with the second lock: the tunnel connected, the DNS record moved from the tunnel on the PC, and the host answered with Cloudflare Access's sign-in when asked with no session. Another tunnel on the same Mac kept running throughout.

## After a restart of the Mac

The watchdog starts Keystone **when you sign in**, not when the Mac starts. What that means depends on two settings of the Mac, both yours to choose:

- **With FileVault on**, macOS has no automatic sign-in. After a restart or a power cut the Mac waits at the sign-in screen, and Keystone is down until someone signs in there. Then it starts within seconds.
- **With FileVault off and automatic sign-in on** (System Settings, Users & Groups), the Mac signs you in by itself after a restart and Keystone starts with nobody touching it. Whoever takes the Mac and switches it on is then signed in as you, with the keychain open.

For a Mac that should always answer:

- **Never sleep.** System Settings, Energy: switch on "Prevent automatic sleeping when the display is off". Or `sudo pmset -a sleep 0 disksleep 0`. `pmset -g` shows what is set.
- **Start again after a power cut.** System Settings, Energy: "Start up automatically after a power failure". Or `sudo pmset -a autorestart 1`.
- A power cut can lose the last moments written (decision 1026). An uninterruptible power supply covers both that and the wait at the sign-in screen.

A restart of the Mac has not been tried: it needs your password.

## Release a new build

    tools/macos/release-keystone.sh --address 127.0.0.1:9080

Before it, the quick gate must be green: `go run ./tools/verify -quick`. After it, run every check: `go run ./tools/verify`.

When the watchdog is registered, the release uses the watchdog's address if the ports agree: a watchdog that keeps Keystone on `0.0.0.0:9080`, for phones on the home network, would otherwise stop a release on `127.0.0.1:9080` a minute later and start it again, cutting every open connection a second time. The smoke tests ask `127.0.0.1` for a server on `0.0.0.0`.

To put Waymarks beside Keystone, so that the admin can offer it to everyone (`/admin/waymarks`), name a checkout of it once, and again only to update it:

    tools/macos/release-keystone.sh --address 127.0.0.1:9080 --waymarks <the checkout's folder>

Two builds are kept, `bin/a/keystone` and `bin/b/keystone`, and `bin/live.txt` names the live one. Only one build ever runs on the data folder. The release:

1. Builds into `bin/next/` while the live server keeps serving.
2. Smoke-tests that build with `go run ./tools/smoke -candidate`: on a free port, with a data folder of its own that holds only the test tenant, and a key file of its own, so it uses neither the live data nor the keychain. A build that fails stops here, and the live server has not been touched.
3. Moves the build into the slot that is not live, in place of the build before last.
4. Makes the hold file `bin/keystone.hold`, so the watchdog starts nothing while the server is down on purpose; stops the live server; copies the databases when the new build carries a migration the live one does not; names the new slot in `bin/live.txt`; starts it; and removes the hold. The server is down for the stop and the start, a few seconds. If anything fails in this step, the build `bin/live.txt` names is started again.
5. Smoke-tests the live server with `go run ./tools/smoke -address`. If that fails and no migration was carried, the build before is started again and the script says so.

It ends by saying which slot is live, the commit it was built from, and the command that switches back.

The server is asked to stop as Ctrl+C asks, so it closes its connections first, and is ended after ten seconds if it has not.

**Only a Keystone of this checkout is ever stopped.** If another program holds the port, the release names it and stops nothing. The Windows script stops whatever listens on the port.

### Switch back

    tools/macos/release-keystone.sh --address 127.0.0.1:9080 --switch-back

stops the live build and starts the other slot's, the build that was live before the last release, in a few seconds. Run again, it switches forward.

### A release that carries a migration

A database that has been through a migration is refused by a build that does not know that migration. So when the new build carries a migration, the release copies every database (with what SQLite keeps beside it, `keystone.json` and each person's `seal.json`) to `data/backups/before-release/<time>/` while the server is stopped, keeps the newest three such copies (`--keep-copies`), and prints the command that goes back:

    tools/macos/release-keystone.sh --address 127.0.0.1:9080 --switch-back --restore "<the copy's folder>"

That puts the copy back and starts the earlier build. **Everything written since the release is lost**: chats, memory, settings. `--switch-back` without `--restore` is refused after such a release, and names the copy. A live server that fails its smoke test after such a release is left running on the new build, for you to choose between a fix and the restore. The first release with two slots copies the databases too, because the build before it left no list of its migrations.

The copy holds databases only, not uploaded files or artifacts, which no migration changes.

### What a release needs

- `go` on the path of the Terminal window it is run from.
- `bin/keystone.hold` must not be there when a release starts: a release or a restore is under way, or one was interrupted. If none is running, delete it.
- A failed release may leave `bin/next/`; the next release removes it.

## Restore a tenant

A restore ([backup-and-restore.md](backup-and-restore.md)) is done with the server stopped and held:

    tools/macos/release-keystone.sh --address 127.0.0.1:9080 --stop-only

then the restore, then `tools/macos/start-keystone.sh --address 127.0.0.1:9080` and delete `bin/keystone.hold`.

## Turn it off

    tools/macos/install-watchdog.sh --remove

takes the agent away. A Keystone that is running keeps running; `release-keystone.sh --stop-only` stops it, and leaves the hold file to delete.

    tools/macos/install-tunnel.sh --remove

takes the tunnel's agent away, so the host name stops reaching this Mac. The tunnel and the DNS record stay as they are.

## Where things are

| What | Where |
| --- | --- |
| The server's output, newest ten runs | `~/Library/Logs/Keystone/keystone-<time>.log` and `.err.log` |
| Each start the watchdog made | `~/Library/Logs/Keystone/restarts.log` |
| What the agent itself printed | `~/Library/Logs/Keystone/watchdog.log` |
| The agent | `~/Library/LaunchAgents/local.keystone.watchdog.plist` |
| The tunnel's agent, file and credentials | `~/Library/LaunchAgents/local.keystone.tunnel.plist`, `~/.cloudflared/<name>.yml`, `~/.cloudflared/<tunnel-id>.json` |
| What `cloudflared` printed | `~/Library/Logs/Keystone/tunnel.log` |
| The builds, the live slot, the hold | `bin/a`, `bin/b`, `bin/live.txt`, `bin/keystone.hold` in the checkout |
| The install master key | The login keychain, item `keystone` |
