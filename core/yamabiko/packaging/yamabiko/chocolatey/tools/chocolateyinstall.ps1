$ErrorActionPreference = 'Stop'
# The release archive is downloaded from GitHub and checked against its
# SHA-256; nothing of it is embedded in this package.
$toolsDir = Split-Path -Parent $MyInvocation.MyCommand.Definition
Install-ChocolateyZipPackage -PackageName 'yamabiko' `
  -Url64bit '{{URL:yamabiko-windows-amd64}}' `
  -Checksum64 '{{SHA256:yamabiko-windows-amd64}}' -ChecksumType64 'sha256' `
  -UnzipLocation $toolsDir
# The panel is a window, not a console program: its shim must not wait on it.
$panel = Get-ChildItem -Path $toolsDir -Recurse -Filter 'yamabiko_gui.exe' | Select-Object -First 1
if ($panel) { New-Item -ItemType File -Path ($panel.FullName + '.gui') -Force | Out-Null }
