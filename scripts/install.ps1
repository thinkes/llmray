param(
    [switch]$NoPlugin
)

$ErrorActionPreference = "Stop"

$Repo = "thinkes/llmray"
$Arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
$Asset = "llmray-windows-$Arch.zip"
$Url = "https://github.com/$Repo/releases/latest/download/$Asset"

$InstallDir = Join-Path $env:LOCALAPPDATA "LLMRay"
$BankDir = Join-Path $env:USERPROFILE ".llmray"
$PluginDir = Join-Path $env:USERPROFILE ".gemini\config\plugins\llmray"

$TmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("llmray-install-" + [System.Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Force -Path $TmpDir | Out-Null

try {
    $ZipPath = Join-Path $TmpDir $Asset
    Write-Host "Downloading $Asset (no Go toolchain required)..."
    Invoke-WebRequest -Uri $Url -OutFile $ZipPath -UseBasicParsing
    Expand-Archive -Path $ZipPath -DestinationPath $TmpDir -Force

    $PkgDir = Join-Path $TmpDir "llmray-windows-$Arch"
    New-Item -ItemType Directory -Force -Path $InstallDir, $BankDir | Out-Null
    Copy-Item -Path (Join-Path $PkgDir "llmray.exe") -Destination (Join-Path $InstallDir "llmray.exe") -Force
    if (Test-Path (Join-Path $PkgDir "data\bank.v1.json.gz")) {
        Copy-Item -Path (Join-Path $PkgDir "data\bank.v1.json.gz") -Destination (Join-Path $BankDir "bank.v1.json.gz") -Force
    }
    Write-Host "Installed CLI binary -> $InstallDir\llmray.exe"

    # Add install directory to current user's PATH if not already present
    $UserPath = [Environment]::GetEnvironmentVariable("Path", "User")
    if (-not $UserPath -or ($UserPath.Split(';') -notcontains $InstallDir)) {
        $NewPath = if ($UserPath) { "$UserPath;$InstallDir" } else { $InstallDir }
        [Environment]::SetEnvironmentVariable("Path", $NewPath, "User")
        Write-Host "Added $InstallDir to user PATH (open a new terminal to use 'llmray' directly)."
    }

    if (-not $NoPlugin) {
        New-Item -ItemType Directory -Force -Path $PluginDir | Out-Null
        Copy-Item -Path (Join-Path $PkgDir "antigravity-plugin\*") -Destination $PluginDir -Recurse -Force
        Write-Host "Installed Antigravity MCP App plugin -> $PluginDir"
    }

    Write-Host ""
    Write-Host "Done! Quick commands:"
    Write-Host "  llmray ui            # Launch local web workbench"
    Write-Host "  llmray update-bank   # Pull latest model bank without reinstalling binary"
} finally {
    Remove-Item -Path $TmpDir -Recurse -Force -ErrorAction SilentlyContinue
}
