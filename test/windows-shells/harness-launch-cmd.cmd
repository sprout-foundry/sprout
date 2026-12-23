@echo off
rem Launcher for the CMD lane, spawned by the driver from $root as a bare
rem leaf filename:
rem   cmd.exe /c call harness-launch-cmd.cmd
rem
rem MSYS/Git Bash may re-quote a Windows-path token in the spawn arguments
rem ('"D:\...cmd"' then fails as "not recognized"), so the inner script's
rem path is not a driver argument: env vars reach native processes verbatim,
rem and this script expands the one the driver sets.
rem
rem The explicit `call` matters: cmd.exe skips the implicit call for the
rem script it dispatches via /c, so without it control would end at the
rem dispatch and the exit code below would never be applied to the lane.
setlocal
if "%HARNESS_CMD_FILE%"=="" (
  echo [%HARNESS_SHELL_NAME%] launcher: HARNESS_CMD_FILE is not set
  exit /b 1
)
call "%HARNESS_CMD_FILE%"
exit /b %ERRORLEVEL%
