[CmdletBinding()]
param(
    [switch]$SkipDb
)

# Runs formatting checks, vet and the complete Go test suite, including MySQL
# integration tests. The integration tests use a separate tongzhou_test database.

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw 'Go was not found on PATH. Install Go 1.26+ or make it available in this terminal.'
}

if (-not $SkipDb) {
    & (Join-Path $PSScriptRoot 'dev-db.ps1') start
}

if ([string]::IsNullOrWhiteSpace($env:TEST_DATABASE_DSN)) {
    $env:TEST_DATABASE_DSN = 'tongzhou:tongzhou_dev@tcp(127.0.0.1:3307)/tongzhou_test?parseTime=true&loc=UTC&charset=utf8mb4'
}

Set-Location -LiteralPath $root

$unformatted = @(& gofmt -l cmd internal web\embed.go)
if ($unformatted.Count -gt 0) {
    Write-Host 'These Go files need gofmt:'
    $unformatted | ForEach-Object { Write-Host "  $_" }
    throw 'Run gofmt -w cmd internal web\embed.go before committing.'
}

& go vet ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

& go test ./... -count=1
exit $LASTEXITCODE

