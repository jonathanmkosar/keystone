# Starting Keystone at sign-in on Windows, and again when it stops

`tools/windows/start-keystone.ps1` starts Keystone in the background with no window, unless something already listens on its address. A Keystone of this checkout listening on the same port at another address only, as one started by hand on the home network's address did on December 5, 2026, is stopped and started again on the right one (written to `logsestarts.log`); anything else on the port is left. It runs this checkout's live build, the slot `bin\live.txt` names (`bin\a\keystone.exe` or `bin\b\keystone.exe`; `bin\keystone.exe` in a checkout that has never been released), with the checkout as its folder, so the data folder is the checkout's `data\`, and writes the server's output to `%LOCALAPPDATA%\Keystone\logs`, keeping the newest ten runs.

## Set it up

Register the watchdog, once:

    powershell -NoProfile -ExecutionPolicy Bypass -File tools\windows\install-watchdog.ps1 -Address 127.0.0.1:9080

It makes the scheduled task "Keystone watchdog", for the signed-in person: at sign-in, and every two minutes after, it runs `start-keystone.ps1 -Watch`, which starts Keystone only when nothing listens on the address. A server that stops on its own, as one did without a word at 7:00 on December 1, 2026, is back within two minutes, and each such start is a line in `%LOCALAPPDATA%\Keystone\logs\restarts.log`. The task runs only while you are signed in, so it needs no password, and through `conhost.exe --headless`, so no window flashes. The address is the one the tunnel sends the domain to; without `-Address` the scripts use Keystone's own default, `127.0.0.1:7900`. `-EveryMinutes` changes the two minutes.

A shortcut in the Startup folder (`shell:startup`) that runs `start-keystone.ps1 -Address 127.0.0.1:9080`, the older way, may stay: the script starts nothing when Keystone is already running.

## Release a new build

    powershell -NoProfile -ExecutionPolicy Bypass -File tools\windows\release-keystone.ps1 -Address 127.0.0.1:9080

Before it, the quick gate must be green: `go run ./tools/verify -quick`. After it, run every check: `go run ./tools/verify`.

Two builds are kept, `bin\a\keystone.exe` and `bin\b\keystone.exe`, and `bin\live.txt` names the live one. Only one build ever runs on the data folder. The release:

1. Builds into `bin\next\` while the live server keeps serving.
2. Smoke-tests that build with `go run ./tools/smoke -candidate`: on a free port, with a data folder of its own that holds only the test tenant. A build that fails stops here, and the live server has not been touched.
3. Moves the build into the slot that is not live, in place of the build before last.
4. Makes the hold file `bin\keystone.hold`, so the watchdog starts nothing while the server is down on purpose; stops the live server; copies the databases when the new build carries a migration the live one does not; names the new slot in `bin\live.txt`; starts it; and removes the hold. The server is down for the stop and the start, a few seconds. If anything fails in this step, the build that was live is started again.
5. Smoke-tests the live server with `go run ./tools/smoke -address`. If that fails and no migration was carried, the build before is started again and the script says so.

It ends by saying which slot is live, the commit it was built from, and the command that switches back.

### Switch back

    powershell -NoProfile -ExecutionPolicy Bypass -File tools\windows\release-keystone.ps1 -Address 127.0.0.1:9080 -SwitchBack

stops the live build and starts the other slot's, the build that was live before the last release, in a few seconds. Run again, it switches forward.

### A release that carries a migration

A database that has been through a migration is refused by a build that does not know that migration: the earlier build stops as it starts. So when the new build carries a migration, the release copies every database (with what SQLite keeps beside it, `keystone.json` and each person's `seal.json`) to `data\backups\before-release\<time>\` while the server is stopped, keeps the newest three such copies (`-KeepCopies`), and prints the command that goes back:

    powershell -NoProfile -ExecutionPolicy Bypass -File tools\windows\release-keystone.ps1 -Address 127.0.0.1:9080 -SwitchBack -Restore "<the copy's folder>"

That puts the copy back and starts the earlier build. **Everything written since the release is lost**: chats, memory, settings. `-SwitchBack` without `-Restore` is refused after such a release, and names the copy. A live server that fails its smoke test after such a release is left running on the new build, for the owner to choose between a fix and the restore. The first release with two slots copies the databases too, because the build before it left no list of its migrations.

The copy holds databases only, not uploaded files or artifacts, which no migration changes.

### What a release needs

- `bin\keystone.hold` must not be there when a release starts: a release or a restore is under way, or one was interrupted. If none is running, delete it.
- A failed release may leave `bin\next\`; the next release removes it.

The hold is in the checkout, not under `%LOCALAPPDATA%`: an agent's sandboxed shell may write there into a view of its own that the scheduled task does not see (found while testing, December 1, 2026).

## Restore a tenant

A restore (`docs/runbooks/backup-and-restore.md`) is done with the server stopped and held:

    powershell -NoProfile -ExecutionPolicy Bypass -File tools\windows\release-keystone.ps1 -Address 127.0.0.1:9080 -StopOnly

then the restore, then `start-keystone.ps1 -Address 127.0.0.1:9080` and delete `bin\keystone.hold`.

## Turn it off

    powershell -NoProfile -ExecutionPolicy Bypass -File tools\windows\install-watchdog.ps1 -Remove

and delete the shortcut from the Startup folder, if there is one.
