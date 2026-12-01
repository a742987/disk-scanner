@echo off
setlocal
rem Double-click launcher: relaunches disk-scanner.exe elevated with a
rem timestamped batch report over all fixed drives (replaces the legacy
rem scan_all_drives.bat / scan_c_only.bat pair).
set "SCRIPT_DIR=%~dp0"
set "EXE=%SCRIPT_DIR%disk-scanner.exe"

if not exist "%EXE%" (
    where disk-scanner >nul 2>nul
    if errorlevel 1 (
        echo disk-scanner.exe not found next to this script or on PATH.
        echo Download it from https://github.com/a742987/disk-scanner/releases
        pause
        exit /b 1
    )
    set "EXE=disk-scanner"
)

echo Starting elevated large-folder scan of all fixed drives...
"%EXE%" --all-drives --elevate --out-dir auto --verbose
if errorlevel 1 (
    echo Scan exited with code %ERRORLEVEL%.
    pause
)
endlocal
