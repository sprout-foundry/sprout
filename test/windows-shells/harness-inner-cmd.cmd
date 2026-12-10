@echo off
rem Per-shell inner harness for the CMD lane. Invoked by the driver via cmd.exe.
rem Mirrors the bash/PowerShell lanes: isolated clone, isolation config dir,
rem phase 1 (explore + write SUMMARY.md), phase 2 (update with a follow-up),
rem asserting both markers at both stages. Reads HARNESS_WORK_DIR_WIN,
rem SPROUT_BIN_WIN, EXAMPLE_REPO, HARNESS_SHELL_NAME from the environment.
rem Exit code 0 on success, 1 on failure.
setlocal
set "WORK=%HARNESS_WORK_DIR_WIN%"
set "BIN=%SPROUT_BIN_WIN%"
set "REPO=%EXAMPLE_REPO%"
set "SHELL=%HARNESS_SHELL_NAME%"

set "CLONE=%WORK%\clone-%SHELL%"
set "CONFIG=%WORK%\config-%SHELL%"
set "DATA=%WORK%\data-%SHELL%"
set "LOGS=%WORK%\logs-%SHELL%"
if not exist "%LOGS%" mkdir "%LOGS%"
cd /d "%WORK%"

git clone --depth 1 "%REPO%" "%CLONE%" > "%LOGS%\clone.log" 2>&1
if errorlevel 1 (
  echo [%SHELL%] clone failed
  type "%LOGS%\clone.log"
  exit /b 1
)
cd /d "%CLONE%"
set "SPROUT_CONFIG_DIR=%CONFIG%"
set "SPROUT_CONFIG=%CONFIG%"
set "SPROUT_DATA_DIR=%DATA%"
set "SPROUT_STATE_DIR=%WORK%\state-%SHELL%"
set "SPROUT_CACHE_DIR=%WORK%\cache-%SHELL%"
set "SPROUT_DAEMON=0"

set "MODEL=deepinfra:deepseek-ai/DeepSeek-V4.1-Flash-1017"
set "PHASE1=Explore the repository at the current directory: read README.md and a couple of source files, then write a file called SUMMARY.md at the repository root. The summary should say what this repository is about and which files you read. Include the literal string HARNESS-PHASE-1 somewhere in SUMMARY.md."
set "PHASE2=Read SUMMARY.md at the repository root. Add a new section at the very end headed exactly '## Follow-up', describing what changed in one or two sentences. Include the literal string HARNESS-PHASE-2 somewhere in the file."

"%BIN%" agent --skip-prompt --no-daemon --model "%MODEL%" "%PHASE1%" > "%LOGS%\phase1.log" 2>&1
if errorlevel 1 (
  echo [%SHELL%] phase 1 failed
  type "%LOGS%\phase1.log"
  exit /b 1
)
if not exist SUMMARY.md (
  echo [%SHELL%] phase 1 did not write SUMMARY.md
  type "%LOGS%\phase1.log"
  exit /b 1
)
findstr /c:"HARNESS-PHASE-1" SUMMARY.md > NUL
if errorlevel 1 (
  echo [%SHELL%] phase 1 SUMMARY.md is missing HARNESS-PHASE-1
  type "%LOGS%\phase1.log"
  exit /b 1
)

"%BIN%" agent --skip-prompt --no-daemon --model "%MODEL%" "%PHASE2%" > "%LOGS%\phase2.log" 2>&1
if errorlevel 1 (
  echo [%SHELL%] phase 2 failed
  type "%LOGS%\phase2.log"
  exit /b 1
)
findstr /c:"HARNESS-PHASE-1" SUMMARY.md > NUL
if errorlevel 1 (
  echo [%SHELL%] phase 2 removed HARNESS-PHASE-1
  type "%LOGS%\phase2.log"
  exit /b 1
)
findstr /c:"HARNESS-PHASE-2" SUMMARY.md > NUL
if errorlevel 1 (
  echo [%SHELL%] phase 2 did not add HARNESS-PHASE-2
  type "%LOGS%\phase2.log"
  exit /b 1
)

echo [%SHELL%] PASS
exit /b 0
