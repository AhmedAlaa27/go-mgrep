# Install mgrep from this clone (Windows).
#
#   powershell -ExecutionPolicy Bypass -File install.ps1              install
#   powershell -ExecutionPolicy Bypass -File install.ps1 -Uninstall   remove it
#
# Installs to %LOCALAPPDATA%\Programs\mgrep and adds that folder to your user PATH (no admin).
# Builds from source when Go is installed (nothing is downloaded). Otherwise downloads
# the prebuilt binary for the checked-out release tag and verifies its SHA-256 checksum.
param([switch]$Uninstall)

$ErrorActionPreference = 'Stop'
$Repo = 'AhmedAlaa27/go-mgrep'
$BinDir = Join-Path $env:LOCALAPPDATA 'Programs\mgrep'
$Exe = Join-Path $BinDir 'mgrep.exe'

Set-Location $PSScriptRoot

# Run git without letting its stderr become a terminating error (Windows PowerShell 5.1 does
# that when $ErrorActionPreference is Stop). Returns git's output, or nothing on failure.
function Invoke-Git {
    $ErrorActionPreference = 'Continue'
    $out = & git @args 2>$null
    if ($LASTEXITCODE -eq 0) { $out }
}

function Get-UserPath { [Environment]::GetEnvironmentVariable('Path', 'User') }

# "v1.2.3" -> [version]1.2.3, anything unparsable -> $null.
function ConvertTo-Version($tag) {
    try { [version](($tag -replace '^v', '') -replace '-.*$', '') } catch { $null }
}

if ($Uninstall) {
    Remove-Item -Force -ErrorAction SilentlyContinue $Exe
    $parts = (Get-UserPath) -split ';' | Where-Object { $_ -and $_ -ne $BinDir }
    [Environment]::SetEnvironmentVariable('Path', ($parts -join ';'), 'User')
    Write-Host "Removed $Exe and its PATH entry."
    exit 0
}

# --- 1. Update check: compare the checked-out tag with the newest tag on origin. ---
$current = Invoke-Git describe --tags --abbrev=0
$latest = Invoke-Git ls-remote --tags --refs --sort=-v:refname origin 'v*' |
    Select-Object -First 1 | ForEach-Object { $_ -replace '.*refs/tags/', '' }

if ($latest -and -not $env:MGREP_SKIP_UPDATE_PROMPT -and
    (ConvertTo-Version $latest) -gt (ConvertTo-Version $current)) {
    $shown = if ($current) { $current } else { 'untagged' }
    Write-Host "A newer version is available: $latest (this clone: $shown)"
    $answer = Read-Host 'Update now with git pull? [y/N]'
    if ($answer -match '^[yY]') {
        & git pull --ff-only
        if ($LASTEXITCODE -ne 0) { throw 'git pull failed.' }
        # Re-run the (possibly updated) script once; the variable stops a second prompt.
        $env:MGREP_SKIP_UPDATE_PROMPT = '1'
        & $PSCommandPath
        exit $LASTEXITCODE
    }
}

# --- 2. Get a binary: build from source, or download the release binary. ---
$version = Invoke-Git describe --tags --always --dirty
if (-not $version) { $version = 'dev' }
New-Item -ItemType Directory -Force $BinDir | Out-Null

$built = $false
if (Get-Command go -ErrorAction SilentlyContinue) {
    Write-Host "Building mgrep $version from source..."
    $env:CGO_ENABLED = '0'
    & go build -trimpath -ldflags "-s -w -X main.version=$version" -o $Exe ./mgrep
    $built = ($LASTEXITCODE -eq 0)
    if (-not $built) { Write-Host 'Build failed, falling back to the prebuilt binary.' }
}

if (-not $built) {
    if (-not $current) {
        throw 'Go is not installed and no release tag is checked out, so there is nothing to download. Install Go (https://go.dev/dl) or check out a release tag (git checkout vX.Y.Z).'
    }
    if ($env:PROCESSOR_ARCHITECTURE -ne 'AMD64') {
        throw "No prebuilt binary for $env:PROCESSOR_ARCHITECTURE. Install Go (https://go.dev/dl) and re-run."
    }
    $asset = 'mgrep-windows-amd64.exe'
    $base = "https://github.com/$Repo/releases/download/$current"
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ([IO.Path]::GetRandomFileName())
    New-Item -ItemType Directory $tmp | Out-Null
    try {
        # Windows PowerShell 5.1 may default to TLS 1.0, which GitHub refuses.
        [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
        Write-Host "Downloading mgrep $current ($asset)..."
        Invoke-WebRequest -UseBasicParsing "$base/$asset" -OutFile (Join-Path $tmp $asset)
        Invoke-WebRequest -UseBasicParsing "$base/checksums.txt" -OutFile (Join-Path $tmp 'checksums.txt')

        # Refuse to install a binary whose hash doesn't match the published checksum.
        $line = Get-Content (Join-Path $tmp 'checksums.txt') | Where-Object { $_ -match " $([regex]::Escape($asset))$" }
        $expected = ($line -split '\s+')[0]
        $actual = (Get-FileHash -Algorithm SHA256 (Join-Path $tmp $asset)).Hash
        if (-not $expected -or $actual -ne $expected) { throw 'Checksum mismatch, refusing to install.' }

        Move-Item -Force (Join-Path $tmp $asset) $Exe
    } finally {
        Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
    }
}

# --- 3. Make sure it can be found. ---
$userPath = Get-UserPath
if (-not (($userPath -split ';') -contains $BinDir)) {
    $newPath = if ($userPath) { "$userPath;$BinDir" } else { $BinDir }
    [Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
    Write-Host "Added $BinDir to your PATH. Open a new terminal to use mgrep."
}
Write-Host "Installed $(& $Exe -version) to $Exe"
