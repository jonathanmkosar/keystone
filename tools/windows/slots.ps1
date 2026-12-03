# Which build is live. Read by start-keystone.ps1 and release-keystone.ps1
# (dot-sourced), so the two agree: docs/runbooks/start-at-sign-in.md.
#
# A release keeps two builds, bin\a\keystone.exe and bin\b\keystone.exe, and
# bin\live.txt names the one that serves: a or b. The other is the build that
# was live before, kept to switch back to. Only the live one is ever started
# on the data folder. A checkout that has never been released has no
# bin\live.txt, and its server is bin\keystone.exe, as rebuild makes it.

function Get-KeystoneLiveSlot([string]$Repo) {
    $file = Join-Path $Repo 'bin\live.txt'
    if (-not (Test-Path $file)) { return '' }
    $slot = ([string](Get-Content $file -TotalCount 1)).Trim()
    if ($slot -ne 'a' -and $slot -ne 'b') {
        throw "bin\live.txt names '$slot', and the slots are a and b."
    }
    return $slot
}

function Get-KeystoneOtherSlot([string]$Slot) {
    if ($Slot -eq 'a') { return 'b' }
    return 'a'
}

function Get-KeystoneExe([string]$Repo) {
    $slot = Get-KeystoneLiveSlot $Repo
    if ($slot) { return Join-Path $Repo "bin\$slot\keystone.exe" }
    return Join-Path $Repo 'bin\keystone.exe'
}
