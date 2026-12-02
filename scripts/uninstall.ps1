param(
    [switch]$Purge
)

$ErrorActionPreference = "Stop"

if ($env:OS -ne "Windows_NT") {
    throw "This uninstaller supports Windows only"
}

$binDir = Join-Path $HOME ".local\bin"
$binary = Join-Path $binDir "cog.exe"

# Remove executable
if (Test-Path -LiteralPath $binary) {
    if (Test-Path -LiteralPath $binary -PathType Container) {
        throw "Expected an executable, found a directory: $binary"
    }
    Remove-Item -LiteralPath $binary -Force
}

# Keep the shared user bin directory on PATH: other tools may depend on it.

# Remove application data when requested
if ($Purge) {
    $roaming = $env:APPDATA
    if (-not $roaming) { $roaming = Join-Path $HOME "AppData\Roaming" }
    $local = $env:LOCALAPPDATA
    if (-not $local) { $local = Join-Path $HOME "AppData\Local" }

    foreach ($directory in @((Join-Path $roaming "CogBench"),
                            (Join-Path $local "CogBench"))) {
        if (Test-Path -LiteralPath $directory) {
            Remove-Item -LiteralPath $directory -Recurse -Force
        }
    }
    Write-Host "CogBench application data removed"
}

Write-Host "CogBench uninstalled"
