# Starts Keystone in the background, with no window, unless something is
# already listening on the address. Windows runs it at sign-in, and every two
# minutes after, through the "Keystone watchdog" scheduled task
# (install-watchdog.ps1), so a server that stops is started again:
# docs/runbooks/start-at-sign-in.md.
#
#   powershell -NoProfile -WindowStyle Hidden -ExecutionPolicy Bypass -File tools\windows\start-keystone.ps1 -Address 127.0.0.1:9080
#
# The server runs from this checkout's bin\keystone.exe, with this checkout as
# its folder, so its data folder is the checkout's data\. Its output goes to
# %LOCALAPPDATA%\Keystone\logs, keeping the newest ten runs.
#
# -Watch is how the watchdog calls it: it starts nothing while the hold file
# bin\keystone.hold exists (a release or a restore is under way,
# release-keystone.ps1 makes it), builds nothing, and writes each start it
# makes to logs\restarts.log, so a server that stopped on its own is on record.
param([string]$Address = '127.0.0.1:7900', [switch]$Watch)

$ErrorActionPreference = 'Stop'
$repo = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$exe = Join-Path $repo 'bin\keystone.exe'
$home_ = Join-Path $env:LOCALAPPDATA 'Keystone'
$logs = Join-Path $home_ 'logs'
New-Item -ItemType Directory -Force $logs | Out-Null

$port = [int]($Address.Split(':')[-1])
if (Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue) {
    exit 0 # already running, or the port is taken: either way, start nothing
}

if ($Watch) {
    if (Test-Path (Join-Path $repo 'bin\keystone.hold')) { exit 0 } # stopped on purpose
    if (-not (Test-Path $exe)) { exit 0 }               # a build is someone else's to make
}

if (-not (Test-Path $exe)) {
    Push-Location $repo
    try { & go build -o bin\keystone.exe ./cmd/keystone } finally { Pop-Location }
    if (-not (Test-Path $exe)) { throw "Keystone could not be built at $exe" }
}

$stamp = Get-Date -Format 'yyyyMMdd-HHmmss'
Start-Process -FilePath $exe -ArgumentList @('serve', '--address', $Address) -WorkingDirectory $repo -WindowStyle Hidden `
    -RedirectStandardOutput (Join-Path $logs "keystone-$stamp.log") `
    -RedirectStandardError (Join-Path $logs "keystone-$stamp.err.log")

if ($Watch) {
    Add-Content -Path (Join-Path $logs 'restarts.log') -Encoding ascii `
        -Value "$(Get-Date -Format 's') nothing listened on $Address; started keystone-$stamp"
}

# Keep the newest ten runs' logs.
Get-ChildItem $logs -Filter 'keystone-*.log' | Where-Object { $_.Name -notlike '*.err.log' } |
    Sort-Object LastWriteTime -Descending | Select-Object -Skip 10 | ForEach-Object {
        Remove-Item $_.FullName, ($_.FullName -replace '\.log$', '.err.log') -ErrorAction SilentlyContinue
    }
