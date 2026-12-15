# Releases a new build of Keystone beside the one that is live, and switches
# to it: docs/runbooks/start-at-sign-in.md, decision 1004.
#
#   powershell -NoProfile -ExecutionPolicy Bypass -File tools\windows\release-keystone.ps1 -Address 127.0.0.1:9080
#
# Two builds are kept, bin\a\keystone.exe and bin\b\keystone.exe, and
# bin\live.txt names the live one (slots.ps1). A release:
#
#   1. builds into bin\next\ while the live server keeps serving;
#   2. smoke-tests that build on a free port with a data folder of its own
#      that holds only the test tenant (go run ./tools/smoke -candidate), so
#      it never opens the live data; a build that fails goes no further and
#      the live server is not touched;
#   3. moves it into the slot that is not live, in place of the build before
#      last;
#   4. holds the watchdog, stops the live server, copies the databases first
#      when the new build carries a migration the live one does not, names
#      the new slot in bin\live.txt, starts it and lets the hold go: the
#      server is down for the stop and the start, a few seconds;
#   5. smoke-tests the live server (go run ./tools/smoke -address). If that
#      fails and no migration was carried, the build before is started again.
#
# Only one build is ever running on the data folder. The full checks follow:
# go run ./tools/verify.
#
# -SwitchBack stops the live build and starts the other slot's, the build
# that was live before. When the live build went live over a migration, the
# earlier build would refuse the databases, so -Restore <folder> must name
# the copy the release made; what was written since that release is lost.
#
# -StopOnly stops the server and leaves the hold in place, for a restore;
# run start-keystone.ps1 afterwards and delete bin\keystone.hold.
param(
    [string]$Address = '127.0.0.1:7900',
    [switch]$StopOnly,
    [switch]$SwitchBack,
    [string]$Restore = '',
    [string]$Data = '',
    [int]$KeepCopies = 3
)

$ErrorActionPreference = 'Stop'
$repo = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
. (Join-Path $PSScriptRoot 'slots.ps1')
$bin = Join-Path $repo 'bin'
$hold = Join-Path $bin 'keystone.hold'
$liveFile = Join-Path $bin 'live.txt'
if (-not $Data) { $Data = Join-Path $repo 'data' }
$port = [int]($Address.Split(':')[-1])
$again = "powershell -NoProfile -ExecutionPolicy Bypass -File tools\windows\release-keystone.ps1 -Address $Address"
New-Item -ItemType Directory -Force $bin | Out-Null

if (Test-Path $hold) {
    throw "A release or a restore is under way: $hold is there. If none is, delete it and run this again."
}

function Set-KeystoneHold {
    Set-Content -Path $hold -Encoding ascii -Value "held by release-keystone.ps1 at $(Get-Date -Format 's')"
}

function Stop-KeystoneServer {
    Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue | ForEach-Object {
        Stop-Process -Id $_.OwningProcess -Force
    }
    # Wait for the port and the binary to be let go.
    for ($i = 0; $i -lt 20 -and (Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue); $i++) {
        Start-Sleep -Milliseconds 500
    }
}

function Start-KeystoneServer {
    & (Join-Path $PSScriptRoot 'start-keystone.ps1') -Address $Address
}

# The migrations a slot's build carries, as the release that built it wrote
# them down, or $null when it did not.
function Get-SlotMigrations([string]$Slot) {
    $file = Join-Path $bin "$Slot\migrations.txt"
    if (-not $Slot -or -not (Test-Path $file)) { return $null }
    return @(Get-Content $file | Where-Object { $_.Trim() })
}

# The migrations this checkout's source carries, tenant and admin.
function Get-SourceMigrations {
    $names = @()
    foreach ($part in @('tenant', 'adminaccount')) {
        $dir = Join-Path $repo "internal\$part\migrations"
        if (Test-Path $dir) {
            $names += Get-ChildItem $dir -Filter '*.sql' | Sort-Object Name | ForEach-Object { "$part/$($_.Name)" }
        }
    }
    return $names
}

# The files a migration can change: every database with what SQLite keeps
# beside it, keystone.json, and each person's seal. Not the copies' own folder.
function Get-DatabaseFiles([string]$Root) {
    $rootFull = (Resolve-Path $Root).Path.TrimEnd('\')
    Get-ChildItem -Path $rootFull -Recurse -File | Where-Object {
        $rel = $_.FullName.Substring($rootFull.Length + 1)
        (-not $rel.StartsWith('backups\')) -and
        ($_.Name -like '*.db' -or $_.Name -like '*.db-*' -or $_.Name -eq 'keystone.json' -or $_.Name -eq 'seal.json')
    } | ForEach-Object { $_.FullName.Substring($rootFull.Length + 1) }
}

# Copies the databases, with the server stopped, to
# data\backups\before-release\<time>\ and keeps the newest $KeepCopies.
function Save-Databases {
    if (-not (Test-Path $Data)) { return '' }
    $all = Join-Path $Data 'backups\before-release'
    $to = Join-Path $all (Get-Date -Format 'yyyyMMdd-HHmmss')
    foreach ($rel in @(Get-DatabaseFiles $Data)) {
        $target = Join-Path $to $rel
        New-Item -ItemType Directory -Force (Split-Path $target) | Out-Null
        Copy-Item (Join-Path $Data $rel) $target -Force
    }
    if (-not (Test-Path $to)) { return '' }
    Get-ChildItem $all -Directory | Sort-Object Name -Descending | Select-Object -Skip $KeepCopies |
        ForEach-Object { Remove-Item $_.FullName -Recurse -Force }
    return $to
}

# Puts a copy back, with the server stopped. What SQLite kept beside a
# database since the copy is removed first: a newer journal beside an older
# database would be applied to it.
function Restore-Databases([string]$From) {
    $fromFull = (Resolve-Path $From).Path.TrimEnd('\')
    $files = @(Get-ChildItem -Path $fromFull -Recurse -File | ForEach-Object { $_.FullName.Substring($fromFull.Length + 1) })
    foreach ($rel in $files) {
        if ($rel -like '*.db') {
            foreach ($side in @('-journal', '-wal', '-shm')) {
                Remove-Item (Join-Path $Data ($rel + $side)) -Force -ErrorAction SilentlyContinue
            }
        }
    }
    foreach ($rel in $files) {
        $target = Join-Path $Data $rel
        New-Item -ItemType Directory -Force (Split-Path $target) | Out-Null
        Copy-Item (Join-Path $fromFull $rel) $target -Force
    }
}

# Runs go from the checkout's folder and says whether it ended well. Its
# output goes to the screen, not into the answer.
function Invoke-Go {
    Push-Location $repo
    try {
        & go @args | Out-Host
        return ($LASTEXITCODE -eq 0)
    } finally { Pop-Location }
}

# Stops the live build and starts the slot named, under the hold. $Before
# runs between the stop and the start. Whatever fails, a server is started:
# the new slot's once bin\live.txt names it, the old one's until then.
function Switch-KeystoneSlot([string]$To, [scriptblock]$Before) {
    Set-KeystoneHold
    try {
        Stop-KeystoneServer
        if ($Before) { & $Before }
        Set-Content -Path $liveFile -Encoding ascii -Value $To
    } finally {
        try { Start-KeystoneServer } finally { Remove-Item $hold -ErrorAction SilentlyContinue }
    }
}

if ($StopOnly) {
    Set-KeystoneHold
    Stop-KeystoneServer
    "Stopped Keystone on $Address. The watchdog is held until $hold is deleted."
    exit 0
}

$live = Get-KeystoneLiveSlot $repo

if ($SwitchBack) {
    if (-not $live) { throw 'No release with two slots has been made here, so there is no build to switch back to.' }
    $other = Get-KeystoneOtherSlot $live
    if (-not (Test-Path (Join-Path $bin "$other\keystone.exe"))) { throw "Slot $other holds no build to switch back to." }
    $note = Join-Path $bin "$live\copy.txt"
    if ((Test-Path $note) -and -not $Restore) {
        $copy = ([string](Get-Content $note -TotalCount 1)).Trim()
        throw ("The live build went live over a migration, and the build in slot $other would refuse the databases as they are now. " +
            "The databases as they were before that release are in $copy. To go back to them, losing what was written since: " +
            "$again -SwitchBack -Restore `"$copy`"")
    }
    if ($Restore -and -not (Test-Path $Restore)) { throw "$Restore is not there." }
    $from = $Restore
    Switch-KeystoneSlot $other { if ($from) { Restore-Databases $from } }
    # The earlier build's page is its own, not this checkout's.
    if (-not (Invoke-Go run ./tools/smoke -address $Address -any-page)) {
        throw "Switched back to slot $other, and the server failed its smoke test. Slot $live is still on disk: $again -SwitchBack"
    }
    if ($from) { "Switched back: slot $other is live on $Address, on the databases from $from." }
    else { "Switched back: slot $other is live on $Address." }
    exit 0
}

# The first release with two slots: the build that is running becomes slot
# b, so there is a build to switch back to.
$legacy = Join-Path $bin 'keystone.exe'
$first = (-not $live) -and (Test-Path $legacy)
if ($first) {
    New-Item -ItemType Directory -Force (Join-Path $bin 'b') | Out-Null
    Copy-Item $legacy (Join-Path $bin 'b\keystone.exe') -Force
    $live = 'b'
}
$idle = Get-KeystoneOtherSlot $live

# 1. Build beside the live server.
$next = Join-Path $bin 'next'
if (Test-Path $next) { Remove-Item $next -Recurse -Force }
New-Item -ItemType Directory -Force $next | Out-Null
if (-not (Invoke-Go build -o (Join-Path $next 'keystone.exe') ./cmd/keystone)) {
    throw 'The build failed. The live server was not touched.'
}
$carries = @(Get-SourceMigrations)
Set-Content -Path (Join-Path $next 'migrations.txt') -Encoding ascii -Value $carries
Push-Location $repo
try {
    $commit = (& git rev-parse --short HEAD)
    if (& git status --porcelain) { $commit = "$commit with changes not committed" }
} finally { Pop-Location }
Set-Content -Path (Join-Path $next 'commit.txt') -Encoding ascii -Value $commit

# 2. Smoke-test it on test data, never the live data.
if (-not (Invoke-Go run ./tools/smoke -candidate (Join-Path $next 'keystone.exe'))) {
    throw 'The new build failed its smoke test on test data. The live server was not touched.'
}

# 3. It takes the place of the build before last.
$had = Get-SlotMigrations $live
$new = @()
if ($null -ne $had) { $new = @($carries | Where-Object { $had -notcontains $_ }) }
$migrates = ($live -and $null -eq $had) -or ($new.Count -gt 0)
$slotDir = Join-Path $bin $idle
if (Test-Path $slotDir) { Remove-Item $slotDir -Recurse -Force }
Move-Item $next $slotDir

# 4. Switch.
$script:copy = ''
Switch-KeystoneSlot $idle { if ($migrates) { $script:copy = Save-Databases } }
if ($script:copy) { Set-Content -Path (Join-Path $slotDir 'copy.txt') -Encoding ascii -Value $script:copy }
if ($first) { Remove-Item $legacy -Force -ErrorAction SilentlyContinue }

# 5. Smoke-test the live server.
if (-not (Invoke-Go run ./tools/smoke -address $Address)) {
    if (-not $live) { throw 'The live server failed its smoke test on the new build, and there is no build before it to start.' }
    if ($script:copy) {
        throw ("The live server failed its smoke test on the new build, which carries a migration, so it was left running. " +
            "To go back to the build and the databases before it: $again -SwitchBack -Restore `"$($script:copy)`"")
    }
    Switch-KeystoneSlot $live $null
    if (Invoke-Go run ./tools/smoke -address $Address -any-page) {
        throw "The live server failed its smoke test on the new build, so the build before it, slot $live, was started again, and it answers."
    }
    throw ("The live server failed its smoke test on the new build. The build before it, slot $live, was started again and does not answer either: " +
        "look at the newest logs in $(Join-Path $env:LOCALAPPDATA 'Keystone\logs').")
}

"Released: slot $idle is live on $Address, built from $commit."
if ($script:copy) {
    if ($null -eq $had) { "The build before it left no list of its migrations, so the databases were copied first, to $($script:copy)." }
    else { "It carries $($new.Count) new migration(s), so the databases were copied first, to $($script:copy)." }
    "To switch back: $again -SwitchBack -Restore `"$($script:copy)`""
} elseif ($live) {
    "The build before it is in slot $live. To switch back: $again -SwitchBack"
}
'Now the full checks: go run ./tools/verify'
