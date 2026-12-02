# Points a host name on the Cloudflare tunnel at Keystone, in the tunnel's
# own config file, and restarts the tunnel. The file belongs to the
# cloudflared service and only an administrator may change it, so run this
# from a PowerShell opened as administrator:
#
#   powershell -NoProfile -ExecutionPolicy Bypass -File tools\windows\route-tunnel-host.ps1 -HostName example.com -Address 127.0.0.1:9080
#
# It keeps a copy of the file first. When the host already has a rule, its
# service line is changed; otherwise a rule is added before the catch-all
# (the first "- service: http_status:..."). It asks cloudflared to check the
# rules, puts the copy back if they do not pass, and otherwise restarts the
# service and shows which rule the host now matches. DNS and Cloudflare
# Access are set in Cloudflare's dashboard, not here.
param(
    [Parameter(Mandatory = $true)][string]$HostName,
    [string]$Address = '127.0.0.1:7900',
    [string]$Config = 'C:\ProgramData\cloudflared\config.yml',
    [string]$Cloudflared = 'C:\WINDOWS\system32\cloudflared.exe'
)

$ErrorActionPreference = 'Stop'
$service = "http://$Address"
$lines = [System.Collections.Generic.List[string]](Get-Content -Path $Config)
$backup = "$Config.$(Get-Date -Format 'yyyyMMdd-HHmmss').backup"
Copy-Item -Path $Config -Destination $backup

$hostRule = '^(\s*)-\s*hostname:\s*["'']?' + [regex]::Escape($HostName) + '["'']?\s*$'
$at = -1
for ($i = 0; $i -lt $lines.Count; $i++) { if ($lines[$i] -match $hostRule) { $at = $i; break } }

if ($at -ge 0) {
    # The host has a rule: change the service line inside it.
    $changed = $false
    for ($j = $at + 1; $j -lt $lines.Count -and $lines[$j] -notmatch '^\s*-\s'; $j++) {
        if ($lines[$j] -match '^(\s*)service:') {
            "was: $($lines[$j].Trim())"
            $lines[$j] = "$($Matches[1])service: $service"
            $changed = $true
            break
        }
    }
    if (-not $changed) { throw "The rule for $HostName has no service line; change $Config by hand." }
} else {
    # No rule yet: add one before the catch-all.
    $catch = -1
    for ($i = 0; $i -lt $lines.Count; $i++) { if ($lines[$i] -match '^(\s*)-\s*service:\s*http_status') { $catch = $i; break } }
    if ($catch -lt 0) { throw "No catch-all rule (- service: http_status:404) in $Config; add the rule by hand." }
    $indent = [regex]::Match($lines[$catch], '^\s*').Value
    $lines.Insert($catch, "$indent  service: $service")
    $lines.Insert($catch, "$indent- hostname: $HostName")
    "added a rule for $HostName"
}

Set-Content -Path $Config -Value $lines -Encoding ascii
& $Cloudflared --config $Config tunnel ingress validate
if ($LASTEXITCODE -ne 0) {
    Copy-Item -Path $backup -Destination $Config -Force
    throw "cloudflared refused the rules; the old file is back. The copy is $backup."
}
Restart-Service -Name cloudflared
& $Cloudflared --config $Config tunnel ingress rule "https://$HostName/"
"Done: $HostName goes to $service. The old file is $backup."
