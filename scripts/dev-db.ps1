[CmdletBinding()]
param(
    [ValidateSet('start', 'stop', 'status')]
    [string]$Action = 'start'
)

# Starts an isolated MySQL 8 development instance owned by this repository.
# It listens on 127.0.0.1:3307 only and stores its data under .local/ (gitignored).
# ASCII-only output keeps Windows PowerShell 5.1 happy.

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$localDir = Join-Path $root '.local'
$dataDir = Join-Path $localDir 'mysql-data'
$runDir = Join-Path $localDir 'run'
$logDir = Join-Path $localDir 'logs'
$iniPath = Join-Path $runDir 'mysql-dev.ini'
$errorLog = Join-Path $logDir 'mysql-error.log'
$port = 3307

$mysqlHome = $env:MYSQL_HOME
if ([string]::IsNullOrWhiteSpace($mysqlHome)) {
    $mysqlHome = 'C:\Program Files\MySQL\MySQL Server 8.0'
}
$mysqlHome = $mysqlHome.TrimEnd('\', '/')
# MYSQL_HOME on some machines points at the server root, on others at its bin/.
if (Test-Path -LiteralPath (Join-Path $mysqlHome 'mysqld.exe')) {
    $mysqlBin = $mysqlHome
    $mysqlHome = Split-Path -Parent $mysqlHome
} else {
    $mysqlBin = Join-Path $mysqlHome 'bin'
}
$mysqld = Join-Path $mysqlBin 'mysqld.exe'
$mysql = Join-Path $mysqlBin 'mysql.exe'
$mysqladmin = Join-Path $mysqlBin 'mysqladmin.exe'
if (-not (Test-Path -LiteralPath $mysqld)) {
    throw "mysqld.exe not found under MYSQL_HOME ($mysqlHome). Set MYSQL_HOME or install MySQL 8."
}

function Test-PortOpen {
    param([int]$Port)
    $client = New-Object System.Net.Sockets.TcpClient
    try {
        $iar = $client.BeginConnect('127.0.0.1', $Port, $null, $null)
        if (-not $iar.AsyncWaitHandle.WaitOne(300)) { return $false }
        $client.EndConnect($iar)
        return $true
    } catch {
        return $false
    } finally {
        $client.Close()
    }
}

function Test-OurMySQL {
    if (-not (Test-PortOpen -Port $port)) { return $false }
    # Windows PowerShell 5.1 can turn native stderr into a terminating error
    # when ErrorActionPreference is Stop, so relax it only around the probe.
    $previous = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try {
        $out = & $mysql '--protocol=tcp' '--host=127.0.0.1' "--port=$port" '--user=root' '-N' '-B' '--raw' '-e' 'SELECT @@datadir;' 2>$null
        $code = $LASTEXITCODE
    } finally {
        $ErrorActionPreference = $previous
    }
    if ($code -ne 0) { return $false }
    $first = @($out) | Select-Object -First 1
    if ($null -eq $first) { return $false }
    $actual = ([string]$first).Trim().Replace('\', '/').TrimEnd('/')
    $expected = $dataDir.Replace('\', '/').TrimEnd('/')
    return [string]::Equals($actual, $expected, [System.StringComparison]::OrdinalIgnoreCase)
}

function Initialize-DevDatabase {
    if (Test-Path -LiteralPath $dataDir) {
        $hasFiles = @(Get-ChildItem -Force -LiteralPath $dataDir | Select-Object -First 1).Count -gt 0
        if ($hasFiles) {
            throw "Data directory exists but is not an initialized MySQL data dir: $dataDir"
        }
    } else {
        New-Item -ItemType Directory -Force -Path $dataDir | Out-Null
    }

    Write-Host 'Initializing isolated MySQL data directory (first run only)...'
    & $mysqld "--defaults-file=$iniPath" '--initialize-insecure' '--console'
    if ($LASTEXITCODE -ne 0) {
        if (Test-Path -LiteralPath $errorLog) {
            Get-Content -LiteralPath $errorLog -Tail 30 | Write-Host
        }
        throw "mysqld --initialize-insecure failed with exit code $LASTEXITCODE"
    }
    if (-not (Test-Path -LiteralPath (Join-Path $dataDir 'mysql'))) {
        throw 'MySQL initialization finished without creating the data directory.'
    }
}

function Invoke-BootstrapSQL {
    $sql = @'
CREATE DATABASE IF NOT EXISTS tongzhou CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
CREATE USER IF NOT EXISTS 'tongzhou'@'127.0.0.1' IDENTIFIED BY 'tongzhou_dev';
ALTER USER 'tongzhou'@'127.0.0.1' IDENTIFIED BY 'tongzhou_dev';
GRANT ALL PRIVILEGES ON tongzhou.* TO 'tongzhou'@'127.0.0.1';
CREATE DATABASE IF NOT EXISTS tongzhou_test CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
GRANT ALL PRIVILEGES ON tongzhou_test.* TO 'tongzhou'@'127.0.0.1';
FLUSH PRIVILEGES;
'@
    $sql | & $mysql '--protocol=tcp' '--host=127.0.0.1' "--port=$port" '--user=root' '--default-character-set=utf8mb4' '--batch'
    if ($LASTEXITCODE -ne 0) {
        throw "Failed to create the application database/user (exit code $LASTEXITCODE)."
    }
}

function Start-DevDatabase {
    if (Test-PortOpen -Port $port) {
        if (Test-OurMySQL) {
            Invoke-BootstrapSQL
            Write-Host "MySQL dev instance is already running on 127.0.0.1:$port."
            return
        }
        throw "Port $port is already in use by a process that is not this project's MySQL instance."
    }

    if (-not (Test-Path -LiteralPath (Join-Path $dataDir 'mysql'))) {
        Initialize-DevDatabase
    }

    $quotedIni = '"' + $iniPath + '"'
    $proc = Start-Process -FilePath $mysqld -ArgumentList @("--defaults-file=$quotedIni") -WindowStyle Hidden -PassThru

    $ready = $false
    for ($i = 0; $i -lt 60; $i++) {
        if ($proc.HasExited) { break }
        if (Test-OurMySQL) {
            $ready = $true
            break
        }
        Start-Sleep -Milliseconds 500
    }
    if (-not $ready) {
        Write-Host "MySQL did not become ready on 127.0.0.1:$port."
        if (Test-Path -LiteralPath $errorLog) {
            Get-Content -LiteralPath $errorLog -Tail 30 | Write-Host
        }
        throw 'MySQL failed to start.'
    }

    Invoke-BootstrapSQL
    Write-Host "MySQL dev instance is ready on 127.0.0.1:$port (database: tongzhou, test database: tongzhou_test)."
    Write-Host "Use '.\scripts\dev-db.ps1 stop' to shut it down."
}

function Stop-DevDatabase {
    if (-not (Test-PortOpen -Port $port)) {
        Write-Host 'MySQL dev instance is not running.'
        return
    }
    if (-not (Test-OurMySQL)) {
        throw "Port $port belongs to another process; refusing to stop it."
    }
    & $mysqladmin '--protocol=tcp' '--host=127.0.0.1' "--port=$port" '--user=root' 'shutdown'
    if ($LASTEXITCODE -ne 0) {
        throw "mysqladmin shutdown failed with exit code $LASTEXITCODE"
    }
    for ($i = 0; $i -lt 40; $i++) {
        if (-not (Test-PortOpen -Port $port)) {
            Write-Host 'MySQL dev instance stopped.'
            return
        }
        Start-Sleep -Milliseconds 500
    }
    throw "MySQL did not release port $port after shutdown."
}

New-Item -ItemType Directory -Force -Path $runDir | Out-Null
New-Item -ItemType Directory -Force -Path $logDir | Out-Null

$baseFwd = $mysqlHome.Replace('\', '/')
$dataFwd = $dataDir.Replace('\', '/')
$logFwd = $errorLog.Replace('\', '/')
$pidFwd = (Join-Path $runDir 'mysqld.pid').Replace('\', '/')
$ini = @"
[mysqld]
basedir=$baseFwd
datadir=$dataFwd
port=$port
bind-address=127.0.0.1
mysqlx=0
log-error=$logFwd
pid-file=$pidFwd
character-set-server=utf8mb4
collation-server=utf8mb4_0900_ai_ci
default-time-zone=+00:00
innodb_buffer_pool_size=64M
max_connections=50
performance_schema=OFF
skip-log-bin
"@
Set-Content -LiteralPath $iniPath -Value $ini -Encoding Ascii

switch ($Action) {
    'start' { Start-DevDatabase }
    'stop' { Stop-DevDatabase }
    'status' {
        if (Test-OurMySQL) {
            Write-Host "MySQL dev instance is running on 127.0.0.1:$port."
        } elseif (Test-PortOpen -Port $port) {
            Write-Host "Port $port is in use by another process."
        } else {
            Write-Host 'MySQL dev instance is stopped.'
        }
    }
}
