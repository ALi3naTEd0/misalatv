# Installs the Store package signed with a throwaway certificate and checks
# MiSalaTV works from inside it. For a CI runner: it trusts that certificate
# on the machine and removes everything at the end.
param([Parameter(Mandatory)] [string]$Msix, [string]$ChromiumTest)
$ErrorActionPreference = "Stop"
$bin = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\10.*\x64\signtool.exe" |
  Sort-Object { [version]$_.Directory.Parent.Name } | Select-Object -Last 1 | ForEach-Object DirectoryName
$tmp = Join-Path $env:RUNNER_TEMP "store-test"; New-Item -ItemType Directory $tmp -Force | Out-Null
$copy = "$tmp\test.msix"; Copy-Item $Msix $copy -Force  # the package to upload stays unsigned
$cert = New-SelfSignedCertificate -Type Custom -Subject "CN=MiSalaTV Test" -KeyUsage DigitalSignature -CertStoreLocation Cert:\CurrentUser\My `
  -TextExtension @("2.5.29.37={text}1.3.6.1.5.5.7.3.3", "2.5.29.19={text}")
Export-Certificate -Cert $cert -FilePath "$tmp\test.cer" | Out-Null
Import-Certificate "$tmp\test.cer" -CertStoreLocation Cert:\LocalMachine\TrustedPeople | Out-Null
& "$bin\signtool.exe" sign /fd SHA256 /sha1 $cert.Thumbprint $copy
if ($LASTEXITCODE) { throw "signtool" }

function Answers { try { Invoke-RestMethod http://127.0.0.1:7791/api/v1/status -TimeoutSec 2 } catch { $null } }
function WaitFor([scriptblock]$ok, [string]$what) {
  foreach ($i in 1..60) { if (& $ok) { return }; Start-Sleep -Milliseconds 500 }
  throw "timed out: $what"
}

# Runs a program with the package's identity, without waiting for it: the
# Windows command does not come back while the program runs.
function InPackage([string]$exe, [string]$arguments) {
  Start-Job -ArgumentList $pkg.PackageFamilyName, $exe, $arguments {
    Invoke-CommandInDesktopPackage -PackageFamilyName $args[0] -AppId MiSalaTV -Command $args[1] -Args $args[2]
  } | Out-Null
}

Add-AppxPackage $copy
$pkg = Get-AppxPackage MiSalaTV.Test
"installed $($pkg.PackageFullName), status $($pkg.Status)"
$log = "$env:LOCALAPPDATA\Packages\$($pkg.PackageFamilyName)\LocalCache\Local\MiSalaTV\Logs\misalatv.log"
try {
  # the Start menu entry
  Start-Process "shell:AppsFolder\$($pkg.PackageFamilyName)!MiSalaTV"
  WaitFor { Answers } "the dashboard after opening the app"
  $s = Answers
  "from the Start menu: version $($s.version), setup_needed $($s.setup_needed)"
  if (-not $s.setup_needed) { throw "expected the setup screen" }
  $p = @(Get-Process misalatv)
  if (-not $p[0].Path.StartsWith($pkg.InstallLocation)) { throw "it runs from $($p[0].Path)" }

  # opened again: the one running stays, and there is no second one
  Start-Process "shell:AppsFolder\$($pkg.PackageFamilyName)!MiSalaTV"
  Start-Sleep 6
  $again = @(Get-Process misalatv)
  if ($again.Count -ne 1 -or $again[0].Id -ne $p[0].Id) { throw "a second MiSalaTV: $($again.Id)" }
  "opened again: still one MiSalaTV"

  # where its data lives
  $data = Get-ChildItem "$env:LOCALAPPDATA\Packages\$($pkg.PackageFamilyName)\LocalCache" -Recurse -Filter misalatv.db | Select-Object -First 1
  "database: $($data.FullName)"
  if (-not $data) { throw "the database is not in the package's own folder" }
  if (Test-Path "$env:APPDATA\misalatv\misalatv.db") { throw "it wrote to the real AppData" }

  # sign-in: what the startup task runs, and that Windows has the task
  Stop-Process -Name misalatv -Force; WaitFor { -not (Answers) } "stopping"
  InPackage "$($pkg.InstallLocation)\misalatv.exe" "app -background"
  WaitFor { Answers } "the dashboard after sign-in"
  "background start: answers"
  $task = (Get-AppxPackageManifest $pkg).Package.Applications.Application.Extensions.Extension
  "startup task: $($task.StartupTask.TaskId), enabled $($task.StartupTask.Enabled), runs $($task.Executable) $($task.Parameters)"
  if ($task.Parameters -ne "app -background") { throw "the startup task lost its parameters" }

  # the sign-in windows of Netflix and Prime: a browser started from inside the
  # package, with its profile in the package's AppData
  if ($ChromiumTest) {
    $out = "$tmp\chromium.txt"
    Set-Content "$tmp\chromium.cmd" "@echo off`r`nmkdir `"%APPDATA%\misalatv\t`" 2>nul`r`nset TMP=%APPDATA%\misalatv\t`r`nset TEMP=%TMP%`r`n`"$ChromiumTest`" -test.v -test.timeout 50s > `"$out`" 2>&1`r`necho exit %ERRORLEVEL%>> `"$out`""
    InPackage "$env:SystemRoot\System32\cmd.exe" "/c `"$tmp\chromium.cmd`""
    foreach ($i in 1..60) { if ((Test-Path $out) -and (Select-String -Quiet '^exit' $out)) { break }; Start-Sleep 1 }
    Get-Content $out
    if (-not (Select-String -Quiet '^exit 0' $out) -or (Select-String -Quiet 'SKIP' $out)) { throw "the browser does not work from inside the package" }
  }
  Get-Content $log -ErrorAction SilentlyContinue | Select-Object -First 5
} catch {
  Get-Content $log -ErrorAction SilentlyContinue | Select-Object -Last 40
  "jobs:"; Get-Job | Format-Table State, HasMoreData | Out-String
  throw
} finally {
  Get-Job | Receive-Job -ErrorAction Continue
  Stop-Process -Name misalatv -Force -ErrorAction SilentlyContinue
  Remove-AppxPackage $pkg.PackageFullName
  Remove-Item "Cert:\LocalMachine\TrustedPeople\$($cert.Thumbprint)", "Cert:\CurrentUser\My\$($cert.Thumbprint)" -ErrorAction SilentlyContinue
}
WaitFor { -not (Get-AppxPackage MiSalaTV.Test) } "uninstalling"
if (Test-Path "$env:LOCALAPPDATA\Packages\$($pkg.PackageFamilyName)") { "left behind: its folder in Packages" } else { "uninstalled cleanly" }
