# Registers the "Keystone watchdog" scheduled task for the signed-in person:
# at sign-in, and every two minutes after, it runs start-keystone.ps1 -Watch,
# which starts Keystone only when nothing listens on the address and no
# release holds it. It runs only while that person is signed in, so it needs
# no password, and through a headless console, so no window flashes.
# docs/runbooks/start-at-sign-in.md.
#
#   powershell -NoProfile -ExecutionPolicy Bypass -File tools\windows\install-watchdog.ps1 -Address 127.0.0.1:9080
#   powershell -NoProfile -ExecutionPolicy Bypass -File tools\windows\install-watchdog.ps1 -Remove
param([string]$Address = '127.0.0.1:7900', [int]$EveryMinutes = 2, [switch]$Remove)

$ErrorActionPreference = 'Stop'
$name = 'Keystone watchdog'

if ($Remove) {
    Unregister-ScheduledTask -TaskName $name -Confirm:$false -ErrorAction SilentlyContinue
    "Removed the task '$name'."
    exit 0
}

$script = Join-Path $PSScriptRoot 'start-keystone.ps1'
$user = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name
$args_ = "--headless powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -File `"$script`" -Address $Address -Watch"
$action = New-ScheduledTaskAction -Execute 'conhost.exe' -Argument $args_ -WorkingDirectory (Split-Path $PSScriptRoot -Parent | Split-Path -Parent)

$atLogon = New-ScheduledTaskTrigger -AtLogOn -User $user
$repeat = New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(1) -RepetitionInterval (New-TimeSpan -Minutes $EveryMinutes)
$settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -StartWhenAvailable `
    -MultipleInstances IgnoreNew -ExecutionTimeLimit (New-TimeSpan -Minutes 5)
$principal = New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Limited

Register-ScheduledTask -TaskName $name -Action $action -Trigger @($atLogon, $repeat) -Settings $settings -Principal $principal `
    -Description "Starts Keystone on $Address when it is not running. tools\windows\install-watchdog.ps1 -Remove takes it away." -Force | Out-Null
"Registered '$name': at sign-in and every $EveryMinutes minutes, for $Address."
