# Offline bootstrap for the disk-scanner offline ZIP (FR-15). Uses ONLY files
# in this directory: verifies the local binary against the bundled
# checksums_sha256.txt, installs it under the user bin dir, runs setup, and
# ends with the machine-readable check. No network, no admin, no prompts.
$ErrorActionPreference = 'Stop'
$Dir = Split-Path -Parent $MyInvocation.MyCommand.Path
function Fail([string]$Message, [string]$Reason) {
    [Console]::Error.WriteLine("install-offline.ps1: $Message")
    [Console]::Error.WriteLine("install-offline.ps1: reason=$Reason")
    exit 1
}

$Arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }
$Asset = "disk-scanner-latest_windows_$Arch.exe"
$Source = Join-Path $Dir $Asset
if (-not (Test-Path $Source)) { Fail "missing $Asset in this offline package" 'asset-missing' }

$HaveGetFileHash = [bool](Get-Command Get-FileHash -ErrorAction SilentlyContinue)
$HaveCertUtil = [bool](Get-Command certutil -ErrorAction SilentlyContinue)
if (-not $HaveGetFileHash -and -not $HaveCertUtil) {
    Fail 'no SHA-256 tool found (need Get-FileHash or certutil)' 'checksum-tool-missing'
}
function Get-Sha([string]$Path) {
    if ($HaveGetFileHash) { return (Get-FileHash $Path -Algorithm SHA256).Hash.ToLower() }
    return (((certutil -hashfile $Path SHA256 | Select-Object -Index 1) -replace '\s', '').ToLower())
}

$Checksums = Join-Path $Dir 'checksums_sha256.txt'
$Line = Get-Content $Checksums | Where-Object { (($_ -split '\s+')[1]).TrimStart('*') -eq $Asset } | Select-Object -First 1
if (-not $Line) { Fail "checksums_sha256.txt has no entry for $Asset" 'checksum-entry-missing' }
$Want = ($Line -split '\s+')[0].ToLower()
try { $Got = Get-Sha $Source } catch { Fail "cannot hash ${Asset}: $_" 'checksum-tool-failed' }
if ($Got -ne $Want) { Fail "sha256 mismatch for $Asset" 'asset-hash-mismatch' }

$BinDir = ((& $Source setup --print-bin-dir) | Select-Object -Last 1).Trim()
if (-not $BinDir) { Fail 'setup --print-bin-dir returned nothing' 'print-bin-dir-failed' }
New-Item -ItemType Directory -Force $BinDir | Out-Null
$Installed = Join-Path $BinDir 'disk-scanner.exe'
try { Copy-Item $Source $Installed -Force } catch { Fail "cannot copy the binary into place: $_" 'install-failed' }
Write-Output "installed: $Installed"

$SkipSkill = $false
& $Installed setup
if ($LASTEXITCODE -ne 0) {
    Write-Output 'note: no agent harness detected; installing the binary only (later: disk-scanner setup --skill-dir DIR)'
    $SkipSkill = $true
    & $Installed setup --agent none
    if ($LASTEXITCODE -ne 0) { Fail 'setup --agent none failed' 'setup-failed' }
}
if ($SkipSkill) { & $Installed setup --check --json --agent none }
else { & $Installed setup --check --json }
if ($LASTEXITCODE -ne 0) { Fail 'setup --check reported failures' 'check-failed' }
Write-Output 'disk-scanner offline bootstrap complete.'