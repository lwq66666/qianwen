[CmdletBinding()]
param(
    [switch]$SkipDb
)

# One-command local development entry point (Windows PowerShell 5.1+ / PowerShell 7+):
#   .\scripts\dev.ps1
# It ensures the isolated MySQL dev instance is running, then starts the Go server
# in the foreground. Press Ctrl+C to stop the server; stop MySQL separately with
# .\scripts\dev-db.ps1 stop.

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw 'Go was not found on PATH. Install Go 1.26+ or make it available in this terminal.'
}

if (-not $SkipDb) {
    & (Join-Path $PSScriptRoot 'dev-db.ps1') start
}

Set-Location -LiteralPath $root
Write-Host ''
Write-Host 'Tongzhou is starting (default address: http://127.0.0.1:8080)'
Write-Host 'Press Ctrl+C to stop the web server.'
Write-Host ''
& go run ./cmd/server
exit $LASTEXITCODE
