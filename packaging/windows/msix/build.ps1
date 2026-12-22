# Packs MiSalaTV for the Microsoft Store (.msix, not signed: the Store signs it).
#
#   build.ps1 -Exe dist\misalatv.exe -AppVersion 0.1.0-beta.5 -Out dist
#
# Exe is built with -H windowsgui -X main.packaged=app. Name, Publisher and
# PublisherName are the ones Partner Center shows under "Product identity";
# without them it is a package for trying only.
param(
  [Parameter(Mandatory)] [string]$Exe,
  [Parameter(Mandatory)] [string]$AppVersion,
  [Parameter(Mandatory)] [string]$Out,
  [string]$Name = "MiSalaTV.Test",
  [string]$Publisher = "CN=MiSalaTV Test",
  [string]$PublisherName = "MiSalaTV"
)
$ErrorActionPreference = "Stop"

# The Store wants a.b.c.0 with a above 0 and each version above the last:
# 0.1.0-beta.5 -> 1.1.5.0, 0.1.0-rc.1 -> 1.1.81.0, 0.1.0 -> 1.1.99.0,
# 0.1.1-beta.1 -> 1.1.101.0. A version that is not a release -> 1.0.1.0.
function StoreVersion([string]$v) {
  if ($v -like "0.0.0-*") { return "1.0.1.0" }
  if ($v -notmatch '^(\d+)\.(\d+)\.(\d+)(?:-(beta|rc)\.(\d+))?$') { throw "no Store version for $v" }
  $n = 99
  if ($Matches[4]) {
    $pre = [int]$Matches[5]
    $max = if ($Matches[4] -eq "beta") { 80 } else { 18 }
    if ($pre -lt 1 -or $pre -gt $max) { throw "$v has no room in the Store's numbers" }
    $n = if ($Matches[4] -eq "beta") { $pre } else { 80 + $pre }
  }
  "$([int]$Matches[1] + 1).$($Matches[2]).$([int]$Matches[3] * 100 + $n).0"
}

$bin = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\10.*\x64\makeappx.exe" |
  Sort-Object { [version]$_.Directory.Parent.Name } | Select-Object -Last 1 | ForEach-Object DirectoryName
if (-not $bin) { throw "the Windows SDK (makeappx) is not installed" }

$dir = Join-Path ([IO.Path]::GetTempPath()) "misalatv-msix-$PID"
New-Item -ItemType Directory $dir | Out-Null
try {
  Copy-Item $Exe "$dir\misalatv.exe"
  Copy-Item "$PSScriptRoot\Assets" "$dir\Assets" -Recurse
  $esc = { param($s) [Security.SecurityElement]::Escape($s) }
  $xml = (Get-Content "$PSScriptRoot\AppxManifest.xml.in" -Raw).
    Replace("@NAME@", (& $esc $Name)).Replace("@PUBLISHER@", (& $esc $Publisher)).
    Replace("@PUBLISHER_NAME@", (& $esc $PublisherName)).Replace("@VERSION@", (StoreVersion $AppVersion))
  [IO.File]::WriteAllText("$dir\AppxManifest.xml", $xml)
  # resources.pri: which icon goes with which screen
  $pri = Join-Path ([IO.Path]::GetTempPath()) "misalatv-pri-$PID.xml"
  & "$bin\makepri.exe" createconfig /cf $pri /dq en-US /o | Out-Null
  if ($LASTEXITCODE) { throw "makepri createconfig" }
  # one package with every size, not one more package per screen
  $cfg = [xml](Get-Content $pri -Raw)
  $split = $cfg.resources.SelectSingleNode("packaging")
  if ($split) { $cfg.resources.RemoveChild($split) | Out-Null; $cfg.Save($pri) }
  & "$bin\makepri.exe" new /pr $dir /cf $pri /mn "$dir\AppxManifest.xml" /of "$dir\resources.pri" /o | Out-Null
  if ($LASTEXITCODE) { throw "makepri new" }
  Remove-Item $pri
  New-Item -ItemType Directory $Out -Force | Out-Null
  $file = Join-Path (Resolve-Path $Out) "misalatv_${AppVersion}_store.msix"
  $said = & "$bin\makeappx.exe" pack /d $dir /p $file /o
  if ($LASTEXITCODE) { $said }
  if ($LASTEXITCODE) { throw "makeappx" }
  $file
} finally { Remove-Item $dir -Recurse -Force }
