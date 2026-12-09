# disk-scanner one-shot agent bootstrap for Windows (INSTALL.md section 2).
# Manifest-driven (FR-11): asset name, URL, sha256 and version all come from
# agent-manifest.json; the manifest itself is verified against
# checksums_sha256.txt. Fail-closed with a stable machine-readable reason
# line. Red lines: never elevated, writes only under the user profile, no
# system PATH edits, no prompts - safe for a headless agent session.
$ErrorActionPreference = 'Stop'
try { [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12 } catch {}

$OwnerRepo = 'a742987/disk-scanner'
$Base = if ($env:DISK_SCANNER_BASE) { $env:DISK_SCANNER_BASE } else { "https://github.com/$OwnerRepo/releases/latest/download" }
function Fail([string]$Message, [string]$Reason) {
    [Console]::Error.WriteLine("install.ps1: $Message")
    [Console]::Error.WriteLine("install.ps1: reason=$Reason")
    exit 1
}
if (-not $Base.StartsWith("https://github.com/$OwnerRepo/")) {
    Fail "DISK_SCANNER_BASE must stay under https://github.com/$OwnerRepo/" 'base-url-not-allowed'
}

$Key = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'windows_arm64' } else { 'windows_amd64' }
$Tmp = Join-Path $env:TEMP ('ds-install-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Force $Tmp | Out-Null
try {
    Write-Output 'downloading agent-manifest.json ...'
    $ManifestPath = Join-Path $Tmp 'agent-manifest.json'
    $ChecksumsPath = Join-Path $Tmp 'checksums_sha256.txt'
    try {
        Invoke-WebRequest -Uri "$Base/agent-manifest.json" -OutFile $ManifestPath -UseBasicParsing
        Invoke-WebRequest -Uri "$Base/checksums_sha256.txt" -OutFile $ChecksumsPath -UseBasicParsing
    } catch { Fail "cannot download manifest/checksums: $_" 'manifest-download-failed' }

    $HaveGetFileHash = [bool](Get-Command Get-FileHash -ErrorAction SilentlyContinue)
    $HaveCertUtil = [bool](Get-Command certutil -ErrorAction SilentlyContinue)
    if (-not $HaveGetFileHash -and -not $HaveCertUtil) {
        Fail 'no SHA-256 tool found (need Get-FileHash or certutil)' 'checksum-tool-missing'
    }
    function Get-Sha([string]$Path) {
        if ($HaveGetFileHash) { return (Get-FileHash $Path -Algorithm SHA256).Hash.ToLower() }
        return (((certutil -hashfile $Path SHA256 | Select-Object -Index 1) -replace '\s', '').ToLower())
    }

    $Line = Get-Content $ChecksumsPath | Where-Object { (($_ -split '\s+')[1]).TrimStart('*') -eq 'agent-manifest.json' } | Select-Object -First 1
    if (-not $Line) { Fail 'checksums_sha256.txt has no agent-manifest.json entry' 'manifest-not-in-checksums' }
    $Want = ($Line -split '\s+')[0].ToLower()
    try { $ManifestHash = Get-Sha $ManifestPath } catch { Fail "cannot hash agent-manifest.json: $_" 'checksum-tool-failed' }
    if ($Want -ne $ManifestHash) { Fail 'agent-manifest.json sha256 mismatch' 'manifest-hash-mismatch' }

    $Manifest = Get-Content $ManifestPath -Raw | ConvertFrom-Json
    $Asset = $Manifest.assets.$Key
    if (-not $Asset -or -not $Asset.file -or -not $Asset.url -or -not $Asset.sha256) {
        Fail "manifest has no complete asset for $Key" 'manifest-asset-missing'
    }
    if (-not $Asset.url.StartsWith("https://github.com/$OwnerRepo/")) {
        Fail "manifest URL is outside $OwnerRepo" 'manifest-url-not-allowed'
    }

    Write-Output "downloading $($Asset.file) (disk-scanner $($Manifest.version)) ..."
    $NewExe = Join-Path $Tmp 'disk-scanner.new.exe'
    try { Invoke-WebRequest -Uri $Asset.url -OutFile $NewExe -UseBasicParsing }
    catch { Fail "cannot download $($Asset.file): $_" 'asset-download-failed' }
    try { $AssetHash = Get-Sha $NewExe } catch { Fail "cannot hash $($Asset.file): $_" 'checksum-tool-failed' }
    if ($AssetHash -ne $Asset.sha256.ToLower()) {
        Fail "sha256 mismatch for $($Asset.file)" 'asset-hash-mismatch'
    }

    $BinDir = ((& $NewExe setup --print-bin-dir) | Select-Object -Last 1).Trim()
    if (-not $BinDir) { Fail 'setup --print-bin-dir returned nothing' 'print-bin-dir-failed' }
    New-Item -ItemType Directory -Force $BinDir | Out-Null
    $Installed = Join-Path $BinDir 'disk-scanner.exe'
    try { Move-Item $NewExe $Installed -Force }
    catch { Fail "cannot move the binary into place: $_" 'install-failed' }
    Write-Output "installed: $Installed"
    if ((Get-Command disk-scanner.exe -ErrorAction SilentlyContinue).Source -ne $Installed) {
        Write-Output "note: make sure $BinDir is on PATH for future shells"
    }

    $SkipSkill = $false
    & $Installed setup
    if ($LASTEXITCODE -ne 0) {
        Write-Output 'note: no agent harness detected; installing the binary only (later: disk-scanner setup --skill-dir DIR)'
        $SkipSkill = $true
        & $Installed setup --agent none
        if ($LASTEXITCODE -ne 0) { Fail 'disk-scanner setup --agent none failed' 'setup-failed' }
    }
    if ($SkipSkill) { & $Installed setup --check --json --agent none }
    else { & $Installed setup --check --json }
    if ($LASTEXITCODE -ne 0) { Fail 'setup --check reported failures' 'check-failed' }
    Write-Output 'disk-scanner bootstrap complete.'
} finally {
    Remove-Item -Recurse -Force $Tmp -ErrorAction SilentlyContinue
}