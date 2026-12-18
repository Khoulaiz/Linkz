# Restarts Linkz, e.g. after replacing Linkz.exe with a newer version.
# Run install.ps1 first.
$ErrorActionPreference = 'Stop'

$command = (Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run').Linkz
# The value is "powershell.exe <arguments>", as install.ps1 wrote it.
$arguments = $command.Substring('powershell.exe '.Length)

Get-Process Linkz -ErrorAction SilentlyContinue | Stop-Process
Start-Sleep -Seconds 1
Start-Process powershell.exe -ArgumentList $arguments -WindowStyle Hidden
Write-Output "restarted Linkz; log: $(Join-Path $env:LOCALAPPDATA 'linkz\linkz.log')"
