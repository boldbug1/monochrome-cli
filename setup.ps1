<#
.SYNOPSIS
    Idempotent, resumable setup script for monochrome-cli (Windows).
    Safe to re-run if interrupted — already-completed steps are skipped.
#>
[CmdletBinding()]
param(
    [switch]$Reset
)

$ErrorActionPreference = "Stop"

$RepoUrl = "https://github.com/boldbug1/monochrome-cli.git"
$RepoDirName = "monochrome-cli"
$StateFile = ".setup-state"
$BinaryName = "monochrome.exe"
$TmpBinary = "monochrome.tmp.exe"

function Write-Step($msg) { Write-Host "`n==> $msg" -ForegroundColor White }
function Write-Ok($msg)   { Write-Host "  [ok] $msg" -ForegroundColor Gray }
function Write-Do($msg)   { Write-Host "  [..] $msg" -ForegroundColor DarkGray }
function Write-Err($msg)  { Write-Host "  [!!] $msg" -ForegroundColor Red }

function Refresh-Path {
    $machine = [System.Environment]::GetEnvironmentVariable("Path", "Machine")
    $user    = [System.Environment]::GetEnvironmentVariable("Path", "User")
    $env:Path = ($machine, $user | Where-Object { $_ }) -join ";"
}

function Load-State($path) {
    $set = @{}
    if (Test-Path $path) {
        Get-Content $path | ForEach-Object {
            $k = $_.Trim()
            if ($k) { $set[$k] = $true }
        }
    }
    return $set
}

function Save-Done($path, $state, $step) {
    $state[$step] = $true
    ($state.Keys | Sort-Object) | Set-Content -Path $path -Encoding UTF8
}

function Has-Cmd($name) {
    return [bool](Get-Command $name -ErrorAction SilentlyContinue)
}

function Ensure-WingetPkg($cmdName, $wingetId) {
    if (Has-Cmd $cmdName) {
        Write-Ok "$cmdName already installed"
        return $true
    }
    if (-not (Has-Cmd "winget")) {
        Write-Err "$cmdName is missing and winget is unavailable. Install $wingetId manually."
        return $false
    }
    Write-Do "Installing $cmdName ($wingetId)..."
    & winget install --id $wingetId --exact --source winget --accept-package-agreements --accept-source-agreements
    if ($LASTEXITCODE -ne 0) {
        Write-Err "winget install failed for $wingetId (exit $LASTEXITCODE)"
        return $false
    }
    Refresh-Path
    if (Has-Cmd $cmdName) {
        Write-Ok "$cmdName installed"
        return $true
    }
    Write-Err "$cmdName installed but not yet visible on PATH. Open a new terminal and re-run setup.ps1."
    return $false
}

# 1. Locate or clone repository (never wipes existing folder).
$inRepo = (Test-Path ".\go.mod") -and (Test-Path ".\cmd\monochrome\main.go")
if (-not $inRepo) {
    Write-Step "Repository"
    if (Test-Path ".\$RepoDirName\go.mod") {
        Write-Ok "Found existing $RepoDirName directory"
    } else {
        if (-not (Has-Cmd "git")) {
            if (-not (Ensure-WingetPkg "git" "Git.Git")) { exit 1 }
        }
        Write-Do "Cloning $RepoUrl..."
        & git clone $RepoUrl $RepoDirName
        if ($LASTEXITCODE -ne 0) {
            Write-Err "git clone failed. Re-run setup.ps1 to retry."
            exit 1
        }
        Write-Ok "Cloned $RepoDirName"
    }
    Set-Location ".\$RepoDirName"
}

$statePath = Join-Path (Get-Location) $StateFile
if ($Reset -and (Test-Path $statePath)) {
    Remove-Item -Force $statePath
    Write-Do "Cleared previous setup state"
}
$state = Load-State $statePath

# 2. Check & install dependencies (always verifies tools exist even if state exists).
Write-Step "Dependencies"
$depsOk = $true
$depsOk = (Ensure-WingetPkg "mpv" "mpv.net") -and $depsOk
$depsOk = (Ensure-WingetPkg "ffmpeg" "Gyan.FFmpeg") -and $depsOk
$depsOk = (Ensure-WingetPkg "go" "GoLang.Go") -and $depsOk
if (-not $depsOk) {
    Write-Err "Fix the missing dependency above and re-run .\setup.ps1 — completed steps will be skipped."
    exit 1
}
Save-Done $statePath $state "deps"

# 3. Download Go modules (Go's module cache automatically resumes partial downloads).
Write-Step "Go modules"
if ($state["deps_go_mod"] -and (Test-Path ".\go.sum") -and -not $Reset) {
    Write-Ok "Modules already downloaded"
} else {
    Write-Do "Downloading dependencies (resumable via Go cache)..."
    & go mod download
    if ($LASTEXITCODE -ne 0) {
        Write-Err "go mod download failed. Re-run .\setup.ps1 to resume."
        exit 1
    }
    Save-Done $statePath $state "deps_go_mod"
    Write-Ok "Modules ready"
}

# 4. Atomic build (writes temp file first so interrupted builds never corrupt monochrome.exe).
Write-Step "Build"
if ($state["build"] -and (Test-Path ".\$BinaryName") -and -not $Reset) {
    Write-Ok "$BinaryName already built (use .\setup.ps1 -Reset to rebuild)"
} else {
    if (Test-Path ".\$TmpBinary") { Remove-Item -Force ".\$TmpBinary" }
    Write-Do "Building $BinaryName..."
    & go build -o ".\$TmpBinary" ./cmd/monochrome
    if ($LASTEXITCODE -ne 0) {
        if (Test-Path ".\$TmpBinary") { Remove-Item -Force ".\$TmpBinary" }
        Write-Err "Build failed. Re-run .\setup.ps1 to retry from cache."
        exit 1
    }
    Move-Item -Force ".\$TmpBinary" ".\$BinaryName"
    Save-Done $statePath $state "build"
    Write-Ok "Built $BinaryName"
}

$extPath = Join-Path (Get-Location) "extension"
Write-Host ""
Write-Host "Setup complete." -ForegroundColor White
Write-Host "  Run:       .\$BinaryName" -ForegroundColor Gray
Write-Host "  Extension: load unpacked folder -> $extPath" -ForegroundColor DarkGray
Write-Host ""
