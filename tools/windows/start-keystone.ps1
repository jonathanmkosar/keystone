# Starts Keystone in the background, with no window, unless something is
# already listening on the address. Windows runs it at sign-in, and every two
# minutes after, through the "Keystone watchdog" scheduled task
# (install-watchdog.ps1), so a server that stops is started again:
# docs/runbooks/start-at-sign-in.md.
#
#   powershell -NoProfile -WindowStyle Hidden -ExecutionPolicy Bypass -File tools\windows\start-keystone.ps1 -Address 127.0.0.1:9080
#
# The server runs from this checkout's live build, with this checkout as its
# folder, so its data folder is the checkout's data\. The live build is the
# slot bin\live.txt names, bin\a\keystone.exe or bin\b\keystone.exe, as
# release-keystone.ps1 leaves it, or bin\keystone.exe in a checkout that has
# never been released (slots.ps1). Its output goes to
# %LOCALAPPDATA%\Keystone\logs, keeping the newest ten runs.
#
# -Watch is how the watchdog calls it: it starts nothing while the hold file
# bin\keystone.hold exists (a release or a restore is under way,
# release-keystone.ps1 makes it), builds nothing, and writes each start it
# makes to logs\restarts.log, so a server that stopped on its own is on record.
param([string]$Address = '127.0.0.1:7900', [switch]$Watch)

$ErrorActionPreference = 'Stop'
$repo = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
. (Join-Path $PSScriptRoot 'slots.ps1')
$exe = Get-KeystoneExe $repo
$slot = Get-KeystoneLiveSlot $repo
$home_ = Join-Path $env:LOCALAPPDATA 'Keystone'
$logs = Join-Path $home_ 'logs'
New-Item -ItemType Directory -Force $logs | Out-Null

$port = [int]($Address.Split(':')[-1])
$wanted = $Address.Substring(0, $Address.LastIndexOf(':')).Trim('[', ']')
$listening = @(Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue)
if ($listening | Where-Object { $_.LocalAddress -in @($wanted, '0.0.0.0', '::') }) {
    exit 0 # already running on this address, or the port is taken there: start nothing
}
if ($listening) {
    # Something listens on this port on another address only. On December 5,
    # 2026 a Keystone started by hand on the home network's address held 9080,
    # so the tunnel, which uses 127.0.0.1, could not reach it, and a check of
    # the port alone took it for running. A Keystone of this checkout is
    # stopped and started again on the right address; anything else is left.
    if ($Watch -and (Test-Path (Join-Path $repo 'bin\keystone.hold'))) { exit 0 }
    $ours = @($listening | ForEach-Object { Get-Process -Id $_.OwningProcess -ErrorAction SilentlyContinue } |
        Where-Object { $_.Path -and $_.Path.StartsWith((Join-Path $repo 'bin'), [StringComparison]::OrdinalIgnoreCase) } |
        Sort-Object Id -Unique)
    if (-not $ours) { exit 0 }
    $ours | Stop-Process -Force
    for ($i = 0; $i -lt 20 -and (Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue); $i++) {
        Start-Sleep -Milliseconds 250
    }
    if ($Watch) {
        Add-Content -Path (Join-Path $logs 'restarts.log') -Encoding ascii `
            -Value "$(Get-Date -Format 's') keystone listened on port $port but not on $wanted; stopped it"
    }
}

if ($Watch) {
    if (Test-Path (Join-Path $repo 'bin\keystone.hold')) { exit 0 } # stopped on purpose
    if (-not (Test-Path $exe)) { exit 0 }               # a build is someone else's to make
}

if (-not (Test-Path $exe)) {
    if ($slot) { throw "bin\live.txt names slot $slot, and $exe is not there. Run release-keystone.ps1." }
    Push-Location $repo
    try { & go build -o bin\keystone.exe ./cmd/keystone } finally { Pop-Location }
    if (-not (Test-Path $exe)) { throw "Keystone could not be built at $exe" }
}

$stamp = Get-Date -Format 'yyyyMMdd-HHmmss'
# The server is started through cmd, which writes its output to the logs.
# Start-Process with its own redirection would hand the server every handle
# this script holds, the caller's output pipe among them, and a caller that
# reads this script's output would then wait for as long as the server runs.
$outLog = Join-Path $logs "keystone-$stamp.log"
$errLog = Join-Path $logs "keystone-$stamp.err.log"
Start-Process -FilePath $env:ComSpec -WorkingDirectory $repo -WindowStyle Hidden `
    -ArgumentList "/s /c `"`"$exe`" serve --address $Address > `"$outLog`" 2> `"$errLog`"`""

if ($Watch) {
    Add-Content -Path (Join-Path $logs 'restarts.log') -Encoding ascii `
        -Value "$(Get-Date -Format 's') nothing listened on $Address; started keystone-$stamp"
}

# Keep the newest ten runs' logs.
Get-ChildItem $logs -Filter 'keystone-*.log' | Where-Object { $_.Name -notlike '*.err.log' } |
    Sort-Object LastWriteTime -Descending | Select-Object -Skip 10 | ForEach-Object {
        Remove-Item $_.FullName, ($_.FullName -replace '\.log$', '.err.log') -ErrorAction SilentlyContinue
    }
