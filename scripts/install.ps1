$ErrorActionPreference = "Stop"

if ($env:OS -ne "Windows_NT") {
    throw "This installer supports Windows only"
}

$repo = "srshkn/cogbench"

# Get latest stable release
$release = Invoke-RestMethod `
    -Uri "https://api.github.com/repos/$repo/releases/latest"

$tag = $release.tag_name

if ($tag -notmatch '^v([0-9][0-9A-Za-z.+_-]*)$') {
    throw "Invalid release tag: $tag"
}

$version = $Matches[1]

# Detect the native Windows architecture, including from 32-bit PowerShell.
$cpu = $env:PROCESSOR_ARCHITEW6432
if ([string]::IsNullOrWhiteSpace($cpu)) {
    $cpu = $env:PROCESSOR_ARCHITECTURE
}

$arch = switch ($cpu) {
    "AMD64" { "amd64" }
    "Arm64" { "arm64" }
    default { throw "Unsupported CPU: $cpu" }
}

$asset = "cog_${version}_windows_${arch}.zip"
$base = "https://github.com/$repo/releases/download/$tag"

# Create temporary directory
$tmp = Join-Path ([System.IO.Path]::GetTempPath()) `
    ("cog-install-" + [guid]::NewGuid())

New-Item -ItemType Directory -Path $tmp -Force |
    Out-Null

$staged = $null
try {
    $archive = Join-Path $tmp $asset
    $checksums = Join-Path $tmp "checksums.txt"

    # Download files
    Invoke-WebRequest -Uri "$base/$asset" `
        -OutFile $archive -UseBasicParsing

    Invoke-WebRequest -Uri "$base/checksums.txt" `
        -OutFile $checksums -UseBasicParsing

    # Verify SHA-256
    $pattern = "^([a-fA-F0-9]{64})\s+\*?$([regex]::Escape($asset))\s*$"

    $line = Get-Content -LiteralPath $checksums |
        Where-Object { $_ -match $pattern } |
        Select-Object -First 1

    if (-not $line) {
        throw "Checksum not found"
    }

    $expected = [regex]::Match(
        $line, $pattern
    ).Groups[1].Value

    $actual = (Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash

    if ($actual -ine $expected) {
        throw "SHA-256 mismatch"
    }

    # Extract executable
    $extracted = Join-Path $tmp "extracted"
    Expand-Archive -LiteralPath $archive `
        -DestinationPath $extracted

    $source = Join-Path $extracted "cog.exe"

    if (-not (Test-Path -LiteralPath $source -PathType Leaf)) {
        throw "cog.exe not found in archive"
    }
    if ((Get-Item -LiteralPath $source).Attributes -band
        [System.IO.FileAttributes]::ReparsePoint) {
        throw "cog.exe must be a regular file"
    }

    # Install for current user
    $binDir = Join-Path $HOME ".local\bin"

    New-Item -ItemType Directory `
        -Path $binDir -Force | Out-Null

    # Stage beside the destination so replacement stays on one filesystem.
    $binary = Join-Path $binDir "cog.exe"
    $staged = Join-Path $binDir (".cog-install-" + [guid]::NewGuid())
    Copy-Item -LiteralPath $source -Destination $staged
    if (Test-Path -LiteralPath $binary -PathType Container) {
        throw "Install destination is a directory: $binary"
    }
    if (Test-Path -LiteralPath $binary) {
        [System.IO.File]::Replace($staged, $binary, $null)
    }
    else {
        [System.IO.File]::Move($staged, $binary)
    }
    $staged = $null

    # Add directory to user PATH
    $userPath = [string][Environment]::GetEnvironmentVariable(
        "Path", "User"
    )

    $entries = @($userPath -split ";" |
        Where-Object { -not [string]::IsNullOrWhiteSpace($_) })

    $exists = @($entries | Where-Object {
        $_.TrimEnd('\') -ieq $binDir.TrimEnd('\')
    }).Count -gt 0

    if (-not $exists) {
        $newPath = (@($entries) + $binDir) -join ";"

        [Environment]::SetEnvironmentVariable(
            "Path", $newPath, "User"
        )
    }

    # Update current PowerShell session
    $sessionEntries = @(([string]$env:Path) -split ";" |
        Where-Object { -not [string]::IsNullOrWhiteSpace($_) })
    if (@($sessionEntries | Where-Object {
        $_.TrimEnd('\') -ieq $binDir.TrimEnd('\')
    }).Count -eq 0) {
        $env:Path = "$binDir;$env:Path"
    }

    Write-Host "CogBench $version installed successfully."
    Write-Host "Run: cog --help"
}
finally {
    if ($staged -and (Test-Path -LiteralPath $staged)) {
        Remove-Item -LiteralPath $staged -Force -ErrorAction SilentlyContinue
    }
    Remove-Item -LiteralPath $tmp -Recurse -Force `
        -ErrorAction SilentlyContinue
}
