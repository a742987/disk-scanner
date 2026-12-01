param(
    [string[]]$Drives = @("C:\", "D:\", "H:\"),
    [string]$MinSize = "1GB",
    [int]$Workers = 32,
    [int]$Top = 100,
    [switch]$VerboseScan
)

$ErrorActionPreference = "Stop"

$script:ScriptDir = Split-Path -Parent $PSCommandPath
$script:StartupLog = Join-Path $script:ScriptDir "scan_startup_error.log"
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

function Test-IsAdministrator {
    $identity = [Security.Principal.WindowsIdentity]::GetCurrent()
    $principal = [Security.Principal.WindowsPrincipal]::new($identity)
    return $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
}

# Parameters travel as Base64 -EncodedCommand: -File cannot bind array
# parameters, and hand-quoted values ending in "\" lose their closing quote
# to Windows command-line parsing.
function ConvertTo-EncodedRelaunchCommand {
    param(
        [string]$ScriptPath,
        [System.Collections.IDictionary]$BoundParameters
    )

    $parts = @("& '" + ($ScriptPath -replace "'", "''") + "'")
    foreach ($bound in $BoundParameters.GetEnumerator()) {
        if ($bound.Value -is [switch]) {
            if ($bound.Value.IsPresent) {
                $parts += "-$($bound.Key)"
            }
        } elseif ($bound.Value -is [System.Array]) {
            $elements = foreach ($element in $bound.Value) {
                "'" + ($element -replace "'", "''") + "'"
            }
            $parts += "-$($bound.Key)", ("(" + ($elements -join ",") + ")")
        } else {
            $parts += "-$($bound.Key)", ("'" + ($bound.Value -replace "'", "''") + "'")
        }
    }
    return [Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes(($parts -join " ")))
}

try {
    if (-not (Test-IsAdministrator)) {
        Write-Host "Administrator permission is required. Relaunching..." -ForegroundColor Yellow
        $relaunchCommand = ConvertTo-EncodedRelaunchCommand -ScriptPath $PSCommandPath -BoundParameters $PSBoundParameters
        $argumentList = @(
            "-NoProfile",
            "-ExecutionPolicy", "Bypass",
            "-NoExit",
            "-EncodedCommand", $relaunchCommand
        )
        Start-Process -FilePath "powershell.exe" -ArgumentList $argumentList -Verb RunAs
        exit
    }

    $scriptDir = $script:ScriptDir
    $pythonScript = Join-Path $scriptDir "find_large_folders.py"
    if (-not (Test-Path $pythonScript)) {
        throw "Cannot find Python scanner: $pythonScript"
    }

    $python = (Get-Command python -ErrorAction Stop).Source
    $timestamp = Get-Date -Format "yyyyMMdd_HHmmss"
    $resultDir = Join-Path $scriptDir "scan_results_$timestamp"
    New-Item -ItemType Directory -Path $resultDir -Force | Out-Null

    Write-Host "Scanner: $pythonScript"
    Write-Host "Results: $resultDir"
    Write-Host "Min size: $MinSize | Workers: $Workers | Top: $Top"
    Write-Host "Mode: concurrent drive scans"
    Write-Host ""

    $summaryRows = @()
    $scanJobs = @()

    foreach ($drive in $Drives) {
        if ($drive -like "\\*") {
            Write-Host "Skip UNC path (local drives only): $drive" -ForegroundColor Yellow
            continue
        }

        if (-not (Test-Path $drive)) {
            Write-Host "Skip missing drive: $drive" -ForegroundColor Yellow
            continue
        }

        $letter = ($drive -replace "[:\\]", "").ToLowerInvariant()
        $csvPath = Join-Path $resultDir "large_folders_${letter}.csv"
        $accessLog = Join-Path $resultDir "large_folders_${letter}_access_errors.txt"
        $runLog = Join-Path $resultDir "large_folders_${letter}_run.log"
        $statusPath = Join-Path $resultDir "large_folders_${letter}_exitcode.txt"

        Write-Host "Starting $drive scan ..." -ForegroundColor Cyan
        $started = Get-Date

        $job = Start-Job -Name "scan_$letter" -ScriptBlock {
            param(
                [string]$Python,
                [string]$PythonScript,
                [string]$Drive,
                [string]$MinSize,
                [int]$Workers,
                [int]$Top,
                [string]$CsvPath,
                [string]$AccessLog,
                [string]$RunLog,
                [string]$StatusPath,
                [bool]$VerboseScan
            )

            $ErrorActionPreference = "Continue"
            [Console]::OutputEncoding = [System.Text.Encoding]::UTF8
            $env:PYTHONIOENCODING = "utf-8"

            try {
                $scannerArgs = @(
                    $PythonScript,
                    "--root", $Drive,
                    "--min-size", $MinSize,
                    "--workers", $Workers,
                    "--top", $Top,
                    "--csv", $CsvPath,
                    "--access-log", $AccessLog
                )

                if ($VerboseScan) {
                    $scannerArgs += "--verbose"
                }

                & $Python @scannerArgs 2>&1 |
                    ForEach-Object { $_.ToString() } |
                    Tee-Object -FilePath $RunLog

                $exitCode = $LASTEXITCODE
                Set-Content -Path $StatusPath -Value $exitCode -Encoding ASCII
            } catch {
                Set-Content -Path $StatusPath -Value 1 -Encoding ASCII
                $message = "Scan job failed for ${Drive}: $($_.Exception.Message)"
                Add-Content -Path $RunLog -Value $message -Encoding UTF8
                Write-Output $message
            }
        } -ArgumentList @(
            $python,
            $pythonScript,
            $drive,
            $MinSize,
            $Workers,
            $Top,
            $csvPath,
            $accessLog,
            $runLog,
            $statusPath,
            [bool]$VerboseScan
        )

        $scanJobs += [pscustomobject]@{
            Drive = $drive
            Job = $job
            Started = $started
            Csv = $csvPath
            AccessLog = $accessLog
            RunLog = $runLog
            StatusPath = $statusPath
        }
    }

    if ($scanJobs.Count -eq 0) {
        Write-Host "No available drives to scan." -ForegroundColor Yellow
    } else {
        Write-Host ""
        Write-Host "Started $($scanJobs.Count) scan jobs. Waiting for all drives..." -ForegroundColor Cyan
        Write-Host ""

        $remaining = @($scanJobs)
        while ($remaining.Count -gt 0) {
            $doneJob = Wait-Job -Job ($remaining.Job) -Any
            $doneItem = $remaining | Where-Object { $_.Job.Id -eq $doneJob.Id } | Select-Object -First 1

            Write-Host "===== Output from $($doneItem.Drive) =====" -ForegroundColor DarkCyan
            Receive-Job -Job $doneJob

            $exitCode = 1
            if (Test-Path $doneItem.StatusPath) {
                $exitCodeText = (Get-Content -Raw -Path $doneItem.StatusPath).Trim()
                if ($exitCodeText -match "^\d+$") {
                    $exitCode = [int]$exitCodeText
                }
            } elseif ($doneJob.State -eq "Completed") {
                $exitCode = 0
            }

            $elapsed = New-TimeSpan -Start $doneItem.Started -End (Get-Date)
            $summaryRows += [pscustomobject]@{
                Drive = $doneItem.Drive
                ExitCode = $exitCode
                Seconds = [math]::Round($elapsed.TotalSeconds, 1)
                Csv = $doneItem.Csv
                AccessLog = $doneItem.AccessLog
                RunLog = $doneItem.RunLog
            }

            if ($exitCode -ne 0) {
                Write-Host "Scan failed for $($doneItem.Drive), exit code $exitCode" -ForegroundColor Red
            } else {
                Write-Host "Finished $($doneItem.Drive) in $([math]::Round($elapsed.TotalSeconds, 1))s" -ForegroundColor Green
            }
            Write-Host ""

            Remove-Job -Job $doneJob
            $remaining = @($remaining | Where-Object { $_.Job.Id -ne $doneJob.Id })
        }
    }

    $summaryPath = Join-Path $resultDir "scan_summary.csv"
    $summaryRows | Export-Csv -Path $summaryPath -NoTypeInformation -Encoding UTF8

    Write-Host "All done."
    Write-Host "Summary: $summaryPath"
    Write-Host "Result directory: $resultDir"
} catch {
    $message = @(
        "Time: $(Get-Date -Format 'yyyy-MM-dd HH:mm:ss')",
        "Error: $($_.Exception.Message)",
        "Script: $PSCommandPath",
        "Stack:",
        $_.ScriptStackTrace
    ) -join [Environment]::NewLine
    Add-Content -Path $script:StartupLog -Value $message -Encoding UTF8
    Write-Host ""
    Write-Host "Scan launcher failed. Details were written to:" -ForegroundColor Red
    Write-Host $script:StartupLog
    Write-Host ""
    Write-Host $message -ForegroundColor Red
}

Read-Host "Press Enter to close"
