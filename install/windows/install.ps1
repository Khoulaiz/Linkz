# Starts Linkz when you log in to Windows, and starts it now. It adds a
# "Linkz" value to HKCU\Software\Microsoft\Windows\CurrentVersion\Run, which
# needs no administrator rights. Running it again replaces that value.
#
# Usage, from the unpacked archive:
#   powershell -ExecutionPolicy Bypass -File install\windows\install.ps1 [path to Linkz.exe]
# Without a path, it uses the Linkz.exe on your PATH, else the one in the
# unpacked archive. Linkz reads %USERPROFILE%\.config\linkz\config.toml.
param([string]$Linkz)
$ErrorActionPreference = 'Stop'

$runKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'
$logDir = Join-Path $env:LOCALAPPDATA 'linkz'
$log = Join-Path $logDir 'linkz.log'
$config = Join-Path $HOME '.config\linkz\config.toml'

if (-not $Linkz) {
    $found = Get-Command Linkz.exe -ErrorAction SilentlyContinue
    $Linkz = if ($found) { $found.Source } else { Join-Path $PSScriptRoot '..\..\Linkz.exe' }
}
$Linkz = [IO.Path]::GetFullPath($Linkz)

if (-not (Test-Path -PathType Leaf $Linkz)) {
    Write-Warning "$Linkz is missing; Linkz will not start until it is there"
}
if (-not (Test-Path -PathType Leaf $config)) {
    Write-Warning "$config is missing; create it with `"Linkz -exampleConfig > $config`" and set linkz_file"
}

New-Item -ItemType Directory -Force $logDir | Out-Null
# A hidden PowerShell starts Linkz, so no console window stays open, and
# writes its output to the log. Single quotes inside the paths are doubled.
$q = { param($s) "'" + $s.Replace("'", "''") + "'" }
$arguments = "-NoProfile -WindowStyle Hidden -Command & $(& $q $Linkz) *>> $(& $q $log)"
Set-ItemProperty -Path $runKey -Name Linkz -Value "powershell.exe $arguments"

Get-Process Linkz -ErrorAction SilentlyContinue | Stop-Process
Start-Process powershell.exe -ArgumentList $arguments -WindowStyle Hidden
Write-Output "Linkz starts at login now: $Linkz; log: $log"
