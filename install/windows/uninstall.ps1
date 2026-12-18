# Stops Linkz and removes the autostart that install.ps1 added.
$ErrorActionPreference = 'Stop'

Remove-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -Name Linkz -ErrorAction SilentlyContinue
Get-Process Linkz -ErrorAction SilentlyContinue | Stop-Process
Write-Output "removed the Linkz autostart"
