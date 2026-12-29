# Install the sls CLI from a GitHub Release.
#   irm https://github.com/protoxon/SLS/releases/latest/download/install-windows.ps1 | iex
#   $env:SLS_VERSION = "v0.3.0"; irm ... | iex
$ErrorActionPreference = "Stop"

$Repo = "protoxon/SLS"
$Version = if ($env:SLS_VERSION) { $env:SLS_VERSION } else { "latest" }

$arch = switch ($env:PROCESSOR_ARCHITECTURE) {
    "AMD64" { "amd64" }
    "ARM64" { "arm64" }
    default {
        throw "unsupported architecture: $($env:PROCESSOR_ARCHITECTURE)"
    }
}

$asset = "sls-cli-windows-$arch.exe"
if ($Version -eq "latest") {
    $url = "https://github.com/$Repo/releases/latest/download/$asset"
} else {
    if (-not $Version.StartsWith("v")) {
        $Version = "v$Version"
    }
    $url = "https://github.com/$Repo/releases/download/$Version/$asset"
}

$bindir = if ($env:SLS_INSTALL_DIR) {
    $env:SLS_INSTALL_DIR
} else {
    Join-Path $env:LOCALAPPDATA "Programs\sls"
}

New-Item -ItemType Directory -Force -Path $bindir | Out-Null
$dest = Join-Path $bindir "sls.exe"

Write-Host "Downloading $url"
Invoke-WebRequest -Uri $url -OutFile $dest

$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
if (-not $userPath) {
    $userPath = ""
}
$pathParts = $userPath.Split(";", [System.StringSplitOptions]::RemoveEmptyEntries)
if ($pathParts -notcontains $bindir) {
    $newPath = if ($userPath) { "$userPath;$bindir" } else { $bindir }
    [Environment]::SetEnvironmentVariable("Path", $newPath, "User")
    $env:Path = "$env:Path;$bindir"
    Write-Host "Added $bindir to the user PATH. Open a new terminal to use sls."
}

Write-Host "Installed sls to $dest"
