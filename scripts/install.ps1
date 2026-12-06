# disk-scanner one-shot agent bootstrap for Windows (INSTALL.md section 2).
# Downloads the checksum-verified release binary into a user bin directory,
# installs the embedded agent skill pack, and verifies the whole chain.
# Red lines: never elevated, writes only under the user profile, no system
# PATH edits, no prompts - safe to run from a headless agent session.
$ErrorActionPreference = 'Stop'
try { [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12 } catch {}

$Base  = 'https://github.com/a742987/disk-scanner/releases/latest/download'
$Asset = 'disk-scanner-latest_windows_amd64.exe'
if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { $Asset = 'disk-scanner-latest_windows_arm64.exe' }

$Tmp = Join-Path $env:TEMP ('ds-install-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Force $Tmp | Out-Null
try {
    Write-Output "downloading $Asset ..."
    $exe = Join-Path $Tmp 'disk-scanner.exe'
    Invoke-WebRequest -Uri "$Base/$Asset" -OutFile $exe -UseBasicParsing
    Invoke-WebRequest -Uri "$Base/checksums_sha256.txt" -OutFile (Join-Path $Tmp 'checksums.txt') -UseBasicParsing

    $line = Get-Content (Join-Path $Tmp 'checksums.txt') |
        Where-Object { $_ -match (' ' + [regex]::Escape($Asset) + '$') } |
        Select-Object -First 1
    if (-not $line) { throw "checksums_sha256.txt has no entry for $Asset" }
    $want = ($line -split '\s+')[0]
    # Get-FileHash ships with Microsoft.PowerShell.Utility, but some hosts
    # cannot load that module; certutil -hashfile exists on every Windows.
    $got = if (Get-Command Get-FileHash -ErrorAction SilentlyContinue) {
        (Get-FileHash $exe -Algorithm SHA256).Hash
    } else {
        ((certutil -hashfile $exe SHA256 | Select-Object -Index 1) -replace '\s', '')
    }
    if ($got -ne $want) { throw "checksum mismatch for ${Asset}: want $want got $got" }
    Write-Output 'checksum verified.'

    $BinDir = ((& $exe setup --print-bin-dir) | Select-Object -Last 1).Trim()
    if (-not $BinDir) { throw 'setup --print-bin-dir returned nothing' }
    New-Item -ItemType Directory -Force $BinDir | Out-Null
    Move-Item $exe (Join-Path $BinDir 'disk-scanner.exe') -Force
    $Installed = Join-Path $BinDir 'disk-scanner.exe'
    Write-Output "installed: $Installed"
    if ((Get-Command disk-scanner.exe -ErrorAction SilentlyContinue).Source -ne $Installed) {
        Write-Output "note: make sure $BinDir is on PATH for future shells"
    }

    & $Installed setup
    if ($LASTEXITCODE -ne 0) { throw "disk-scanner setup failed (exit $LASTEXITCODE)" }
    & $Installed setup --check --json
    if ($LASTEXITCODE -ne 0) { throw "disk-scanner setup --check reported failures (exit $LASTEXITCODE)" }
    Write-Output 'disk-scanner bootstrap complete.'
} finally {
    Remove-Item -Recurse -Force $Tmp -ErrorAction SilentlyContinue
}
