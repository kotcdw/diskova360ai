$ErrorActionPreference = 'Stop'

$toolsDir = Split-Path -Parent $MyInvocation.MyCommand.Definition
$packageDir = Split-Path -Parent $toolsDir

$packageArgs = @{
  PackageName   = 'diskovaai'
  Url64bit      = 'https://github.com/diskovaai/diskovaai/releases/download/v0.1.0/diskovaai_0.1.0_windows_amd64.zip'
  UnzipLocation = $packageDir
  Checksum64    = 'PLACEHOLDER'
  ChecksumType64 = 'sha256'
}

Install-ChocolateyZipPackage @packageArgs
