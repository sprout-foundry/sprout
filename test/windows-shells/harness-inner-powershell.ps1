<#
.SYNOPSIS
  Per-shell inner harness for the PowerShell lane. Invoked by the driver via
  powershell.exe with env vars: HARNESS_WORK_DIR_WIN, SPROUT_BIN_WIN,
  EXAMPLE_REPO, HARNESS_SHELL_NAME. Mirrors the bash/cmd lanes: isolated
  clone, isolation config dir, phase 1 (explore + write SUMMARY.md),
  phase 2 (update with a follow-up), asserting both markers at both stages.
.EXIT 0 on success, 1 on failure.
#>
$ErrorActionPreference = "Continue"

$work = $env:HARNESS_WORK_DIR_WIN
$bin = $env:SPROUT_BIN_WIN
$repo = $env:EXAMPLE_REPO
$shell = $env:HARNESS_SHELL_NAME

$cloneDir = Join-Path $work "clone-$shell"
$configDir = Join-Path $work "config-$shell"
$dataDir = Join-Path $work "data-$shell"
$logDir = Join-Path $work "logs-$shell"
New-Item -ItemType Directory -Force -Path $logDir | Out-Null
Set-Location $work

git clone --depth 1 $repo $cloneDir 2>&1 | Tee-Object -FilePath (Join-Path $logDir "clone.log")
if ($LASTEXITCODE -ne 0) {
    Write-Error "[$shell] clone failed"
    exit 1
}
Set-Location $cloneDir
$env:SPROUT_CONFIG_DIR = $configDir
$env:SPROUT_CONFIG = $configDir
$env:SPROUT_DATA_DIR = $dataDir
$env:SPROUT_STATE_DIR = Join-Path $work "state-$shell"
$env:SPROUT_CACHE_DIR = Join-Path $work "cache-$shell"
$env:SPROUT_DAEMON = "0"

$model = "deepinfra:deepseek-ai/DeepSeek-V4.1-Flash-1017"
$phase1 = "Explore the repository at the current directory: read README.md and a couple of source files, then write a file called SUMMARY.md at the repository root. The summary should say what this repository is about and which files you read. Include the literal string HARNESS-PHASE-1 somewhere in SUMMARY.md."
$phase2 = "Read SUMMARY.md at the repository root. Add a new section at the very end headed exactly '## Follow-up', describing what changed in one or two sentences. Include the literal string HARNESS-PHASE-2 somewhere in the file."

& $bin agent --skip-prompt --no-daemon --model $model $phase1 2>&1 | Tee-Object -FilePath (Join-Path $logDir "phase1.log")
if ($LASTEXITCODE -ne 0) {
    Write-Error "[$shell] phase 1 failed with exit code $LASTEXITCODE"
    exit 1
}
$p1 = Select-String -Path "SUMMARY.md" -Pattern "HARNESS-PHASE-1" -Quiet
if (-not (Test-Path "SUMMARY.md") -or -not $p1) {
    Write-Error "[$shell] phase 1 did not write SUMMARY.md with HARNESS-PHASE-1"
    exit 1
}

& $bin agent --skip-prompt --no-daemon --model $model $phase2 2>&1 | Tee-Object -FilePath (Join-Path $logDir "phase2.log")
if ($LASTEXITCODE -ne 0) {
    Write-Error "[$shell] phase 2 failed with exit code $LASTEXITCODE"
    exit 1
}
$p1After = Select-String -Path "SUMMARY.md" -Pattern "HARNESS-PHASE-1" -Quiet
$p2 = Select-String -Path "SUMMARY.md" -Pattern "HARNESS-PHASE-2" -Quiet
if (-not $p1After -or -not $p2) {
    Write-Error "[$shell] phase 2 did not produce SUMMARY.md with both markers (HARNESS-PHASE-1 and HARNESS-PHASE-2)"
    exit 1
}

Write-Output "[$shell] PASS"
exit 0
