# Installs the mtk binary into ~/.mtk/bin.
$ErrorActionPreference = 'Stop'
$dest = Join-Path $env:USERPROFILE '.mtk\bin'
New-Item -ItemType Directory -Force -Path $dest | Out-Null
$base = 'https://github.com/it-montaki/mtk-cli/releases/latest/download'
$asset = 'mtk_windows_amd64.exe'
$tmp = Join-Path $env:USERPROFILE '.mtk\cache'
New-Item -ItemType Directory -Force -Path $tmp | Out-Null
Invoke-WebRequest -Uri "$base/SHA256SUMS" -OutFile (Join-Path $tmp 'SHA256SUMS')
Invoke-WebRequest -Uri "$base/$asset" -OutFile (Join-Path $tmp $asset)
$expected = (Select-String -Path (Join-Path $tmp 'SHA256SUMS') -Pattern ([regex]::Escape($asset))).Line.Split(' ')[0]
$actual = (Get-FileHash -Algorithm SHA256 (Join-Path $tmp $asset)).Hash.ToLower()
if ($expected -ne $actual) {
  throw "checksum mismatch for $asset"
}
Copy-Item (Join-Path $tmp $asset) (Join-Path $dest 'mtk.exe') -Force
$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if ($userPath -notlike "*$dest*") {
  [Environment]::SetEnvironmentVariable('Path', "$dest;$userPath", 'User')
}
$env:Path = "$dest;$env:Path"
Write-Output "Installed $(Join-Path $dest 'mtk.exe')"
