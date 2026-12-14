@echo off
rem Launcher for the CMD lane, spawned by the driver as:
rem   cmd.exe /c call harness-launch-cmd.cmd
rem
rem MSYS/Git Bash re-quotes any token that looks like a Windows path, so the
rem inner script's path cannot be a literal driver argument ('"D:\...cmd"' is
rem then "not recognized"). The driver hands the path over in an environment
rem variable instead: env vars reach native Windows processes verbatim, and
rem this script is itself spawned by a bare filename from the repo dir.
setlocal
if "%HARNESS_CMD_FILE%"=="" (
  echo [%HARNESS_SHELL_NAME%] launcher: HARNESS_CMD_FILE is not set
  exit /b 1
)
call "%HARNESS_CMD_FILE%"
exit /b %ERRORLEVEL%
