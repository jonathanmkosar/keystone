# Releases a new build of Keystone without the watchdog getting in the way:
# makes the hold file, stops the server on the address, builds
# bin\keystone.exe, starts it again with start-keystone.ps1, and removes the
# hold. The hold is removed even when the build fails, and then the old
# binary is started again, so the server is never left stopped.
# docs/runbooks/start-at-sign-in.md.
#
#   powershell -NoProfile -ExecutionPolicy Bypass -File tools\windows\release-keystone.ps1 -Address 127.0.0.1:9080
#
# -StopOnly stops the server and leaves the hold in place, for a restore;
# run start-keystone.ps1 afterwards and delete bin\keystone.hold.
param([string]$Address = '127.0.0.1:7900', [switch]$StopOnly)

$ErrorActionPreference = 'Stop'
$repo = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$hold = Join-Path $repo 'bin\keystone.hold'
New-Item -ItemType Directory -Force (Join-Path $repo 'bin') | Out-Null
Set-Content -Path $hold -Encoding ascii -Value "held by release-keystone.ps1 at $(Get-Date -Format 's')"

$port = [int]($Address.Split(':')[-1])
Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue | ForEach-Object {
    Stop-Process -Id $_.OwningProcess -Force
}
# Wait for the port and the binary to be let go.
for ($i = 0; $i -lt 20 -and (Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue); $i++) {
    Start-Sleep -Milliseconds 500
}
if ($StopOnly) {
    "Stopped Keystone on $Address. The watchdog is held until $hold is deleted."
    exit 0
}

$built = $true
try {
    Push-Location $repo
    & go build -o bin\keystone.exe ./cmd/keystone
    if ($LASTEXITCODE -ne 0) { $built = $false }
} finally {
    Pop-Location
    & (Join-Path $PSScriptRoot 'start-keystone.ps1') -Address $Address
    Remove-Item $hold -ErrorAction SilentlyContinue
}
if (-not $built) { throw 'The build failed; the previous binary was started again.' }
"Released: Keystone rebuilt and started on $Address."
