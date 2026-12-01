# Starting Keystone at sign-in on Windows, and again when it stops

`tools/windows/start-keystone.ps1` starts Keystone in the background with no window, unless something already listens on its address. It runs this checkout's `bin\keystone.exe` with the checkout as its folder, so the data folder is the checkout's `data\`, and writes the server's output to `%LOCALAPPDATA%\Keystone\logs`, keeping the newest ten runs.

## Set it up

Register the watchdog, once:

    powershell -NoProfile -ExecutionPolicy Bypass -File tools\windows\install-watchdog.ps1 -Address 127.0.0.1:9080

It makes the scheduled task "Keystone watchdog", for the signed-in person: at sign-in, and every two minutes after, it runs `start-keystone.ps1 -Watch`, which starts Keystone only when nothing listens on the address. A server that stops on its own, as one did without a word at 7:00 on December 1, 2026, is back within two minutes, and each such start is a line in `%LOCALAPPDATA%\Keystone\logs\restarts.log`. The task runs only while you are signed in, so it needs no password, and through `conhost.exe --headless`, so no window flashes. The address is the one the tunnel sends the domain to; without `-Address` the scripts use Keystone's own default, `127.0.0.1:7900`. `-EveryMinutes` changes the two minutes.

A shortcut in the Startup folder (`shell:startup`) that runs `start-keystone.ps1 -Address 127.0.0.1:9080`, the older way, may stay: the script starts nothing when Keystone is already running.

## Release a new build

    powershell -NoProfile -ExecutionPolicy Bypass -File tools\windows\release-keystone.ps1 -Address 127.0.0.1:9080

It makes the hold file `bin\keystone.hold`, so the watchdog starts nothing while the server is down on purpose; stops the server; builds `bin\keystone.exe`; starts it again; and removes the hold. If the build fails, the old binary is started again and the hold is still removed.

The hold is in the checkout, not under `%LOCALAPPDATA%`: an agent's sandboxed shell may write there into a view of its own that the scheduled task does not see (found while testing, December 1, 2026).

## Restore a tenant

A restore (`docs/runbooks/backup-and-restore.md`) is done with the server stopped and held:

    powershell -NoProfile -ExecutionPolicy Bypass -File tools\windows\release-keystone.ps1 -Address 127.0.0.1:9080 -StopOnly

then the restore, then `start-keystone.ps1 -Address 127.0.0.1:9080` and delete `bin\keystone.hold`.

## Turn it off

    powershell -NoProfile -ExecutionPolicy Bypass -File tools\windows\install-watchdog.ps1 -Remove

and delete the shortcut from the Startup folder, if there is one.
