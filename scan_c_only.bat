@echo off
setlocal
set "SCRIPT_DIR=%~dp0"
set "SCRIPT_FILE=%SCRIPT_DIR%scan_all_drives.ps1"

echo Starting C-drive scan as Administrator...
echo Script: "%SCRIPT_FILE%"
echo.

powershell.exe -NoProfile -ExecutionPolicy Bypass -Command "Start-Process -FilePath 'powershell.exe' -Verb RunAs -ArgumentList @('-NoProfile','-ExecutionPolicy','Bypass','-NoExit','-File','\"%SCRIPT_FILE%\"','-Drives','@(\"C:\\\"")','-MinSize','1GB','-Workers','32','-Top','100')"

if errorlevel 1 (
    echo Failed to start Administrator PowerShell.
    pause
)
endlocal