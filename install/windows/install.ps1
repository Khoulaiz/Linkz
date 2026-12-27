# Install the bundled Linkz, or register an existing executable for startup.
# Usage: powershell -ExecutionPolicy Bypass -File install\windows\install.ps1 [path to installed Linkz.exe]
param([string]$Linkz)
$ErrorActionPreference = 'Stop'

$runKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'
$logDir = Join-Path $env:LOCALAPPDATA 'linkz'
$log = Join-Path $logDir 'linkz.log'
$config = Join-Path $HOME '.config\linkz\config.toml'
$q = { param($s) "'" + $s.Replace("'", "''") + "'" }

function Stop-Linkz {
    # Earlier releases registered the executable in the unpacked folder.
    [string]$previous = Get-ItemPropertyValue -LiteralPath $runKey -Name Linkz -ErrorAction SilentlyContinue
    foreach ($process in Get-Process -Name Linkz -ErrorAction SilentlyContinue) {
        if ($process.Path -and ($process.Path -eq $Linkz -or $previous.Contains("& $(& $q $process.Path) *>>"))) {
            Stop-Process -InputObject $process -PassThru | Wait-Process -Timeout 30
        }
    }
}

if ($Linkz) {
    $Linkz = [IO.Path]::GetFullPath($Linkz)
    if (-not (Test-Path -LiteralPath $Linkz -PathType Leaf)) {
        throw "Linkz executable not found at $Linkz"
    }
    Stop-Linkz
} else {
    $source = Join-Path $PSScriptRoot '..\..\Linkz.exe'
    if (-not (Test-Path -LiteralPath $source -PathType Leaf)) {
        throw 'Run this script from the unpacked release or supply the path to an installed Linkz.exe.'
    }
    $bin = Join-Path $env:LOCALAPPDATA 'Programs\Linkz'
    $Linkz = Join-Path $bin 'Linkz.exe'
    New-Item -ItemType Directory -Force -Path $bin | Out-Null
    $existing = Get-Item -LiteralPath $Linkz -Force -ErrorAction SilentlyContinue
    if ($existing -and ($existing.PSIsContainer -or ($existing.Attributes -band [IO.FileAttributes]::ReparsePoint))) {
        throw "Refusing to replace a link or directory at $Linkz"
    }

    $stage = Join-Path $bin ([IO.Path]::GetRandomFileName())
    try {
        Copy-Item -LiteralPath $source -Destination $stage
        Unblock-File -LiteralPath $stage
        Stop-Linkz
        if ($existing) {
            [IO.File]::Replace($stage, $Linkz, [System.Management.Automation.Language.NullString]::Value)
        } else {
            [IO.File]::Move($stage, $Linkz)
        }
    } finally {
        if (Test-Path -LiteralPath $stage) { Remove-Item -LiteralPath $stage }
    }

    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    if (($userPath -split ';').TrimEnd('\') -notcontains $bin) {
        $newPath = if ($userPath) { $userPath.TrimEnd(';') + ';' + $bin } else { $bin }
        [Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
        Write-Output "Added $bin to your PATH. Open a new terminal to use Linkz."
    }
    Write-Output "Installed $Linkz"
}

if (-not (Test-Path -LiteralPath $config -PathType Leaf)) {
    Write-Warning "Set linkz_file in $config and rerun the installer."
}

New-Item -ItemType Directory -Force -Path $logDir | Out-Null
# A hidden PowerShell starts Linkz at login and writes its output to the log.
$arguments = "-NoProfile -WindowStyle Hidden -Command & $(& $q $Linkz) *>> $(& $q $log)"
Set-ItemProperty -LiteralPath $runKey -Name Linkz -Value "powershell.exe $arguments"
Start-Process powershell.exe -ArgumentList $arguments -WindowStyle Hidden
Write-Output "Linkz starts at login now: $Linkz; log: $log"
