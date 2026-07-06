#!/usr/bin/env pwsh
# DiskovaAI Install Script (Windows)
param(
    [string]$Version = "latest",
    [string]$InstallDir = "",
    [switch]$Force
)

$Repo = "diskovaai/diskovaai"

if (-not $InstallDir) {
    $InstallDir = Join-Path $env:USERPROFILE ".diskovaai\bin"
}

$BinDir = $InstallDir
Write-Host "Installing DiskovaAI to $BinDir" -ForegroundColor Cyan

if (-not (Test-Path $BinDir)) {
    New-Item -ItemType Directory -Path $BinDir -Force | Out-Null
}

$OldPath = [Environment]::GetEnvironmentVariable("Path", "User")
if ($OldPath -notlike "*$BinDir*") {
    [Environment]::SetEnvironmentVariable("Path", "$OldPath;$BinDir", "User")
    $env:Path += ";$BinDir"
    Write-Host "Added $BinDir to PATH" -ForegroundColor Green
}

$diskovaaiPath = Join-Path $BinDir "diskovaai.exe"
if ((Test-Path $diskovaaiPath) -and -not $Force) {
    Write-Host "DiskovaAI already installed at $diskovaaiPath" -ForegroundColor Yellow
    Write-Host "Use -Force to reinstall or run: diskovaai" -ForegroundColor Yellow
    return
}

Write-Host @"

  ____  _  _    __   ____    __    _  _  ____    __
 (_  _)( \/ )  / _\ (  _ \  / _\  / )( \(  _ \  / _\
   )(  / \/ \ /    \ )   / /    \ ) \/ ( ) __/ /    \
  (__) \_)(_/ \_/\_/(__\_) \_/\_/ \____/(__)   \_/\_/

  Open source AI coding agent

"@ -ForegroundColor Magenta

Write-Host @"

To configure, create ~/.diskovaai/diskovaai.json or set env vars:
  `$env:DISKOVA_OPENAI_KEY = ""sk-..."""
  `$env:DISKOVA_ANTHROPIC_KEY = ""sk-ant-..."""

Run: diskovaai --help

"@ -ForegroundColor Cyan
