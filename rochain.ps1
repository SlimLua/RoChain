#requires -Version 7.2
param([ValidateSet('explorer','open','dev','demo','live')][string]$Action = 'demo')
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
if (!$IsWindows -or [Runtime.InteropServices.RuntimeInformation]::OSArchitecture -ne 'X64') {
    throw 'The local launcher requires Windows x64.'
}
. "$PSScriptRoot\scripts\tools.ps1"

. "$PSScriptRoot/scripts/explorer.ps1"
if ($Action -eq 'explorer') {
    $Action = 'dev'
    if ((Test-Path -LiteralPath $ownerFile) -and (Get-Process -Name owner -ErrorAction SilentlyContinue | Where-Object { $_.Path -like "$PSScriptRoot\.local\run-*\owner.exe" })) { $Action = 'open' }
}
if ($Action -eq 'open') { Open-RoChainExplorer; return }

function Get-FreePort {
    $listener = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback, 0)
    try {
        $listener.Start()
        return $listener.LocalEndpoint.Port
    } finally { $listener.Stop() }
}

function Start-LocalDatabase {
    # A direct invocation can leave PostgreSQL holding a pipeline's output handles.
    # Wait for pg_ctl alone. Its child must keep running for this session.
    $log = Join-Path $work ("postgres-" + (Split-Path $data -Leaf) + ".log")
    $arguments = "-D `"$data`" -w -t 20 -l `"$log`" -o `"-h 127.0.0.1 -p $env:ROCHAIN_DB_PORT`" start"
    $control = Start-Process -FilePath (Get-Command pg_ctl.exe).Source -ArgumentList $arguments -WindowStyle Hidden -PassThru -RedirectStandardError "$work\control.log"
    try {
        $control.WaitForExit()
        if ($control.ExitCode -ne 0) {
            Get-Content "$work\control.log","$log" -Tail 12 -ErrorAction SilentlyContinue
            throw 'Database start failed'
        }
        Write-Host 'PostgreSQL started'
    } finally { $control.Dispose() }
}

function Stop-LocalDatabase {
    pg_ctl.exe -D $data -w -t 20 -m fast stop
    if ($LASTEXITCODE -ne 0) { throw 'Database stop failed' }
}

function Invoke-DatabaseCommand($Command) {
    $result = & $api $Command
    if ($LASTEXITCODE -ne 0) { throw "$Command failed" }
    Write-Host "$Command $result"
    return $result
}

function Start-OwnerConsole {
    $ownerExe = Join-Path $work 'owner.exe'
    go.exe build -buildvcs=false -mod=readonly -o $ownerExe ./backend/cmd/owner
    if ($LASTEXITCODE -ne 0) { throw 'Owner console build failed' }
    $ownerKey = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
    $prev = $env:ROCHAIN_OWNER_DIGEST
    try {
        $env:ROCHAIN_OWNER_DIGEST = $ownerKey
        $proc = Start-Process -FilePath $ownerExe -WindowStyle Hidden -PassThru -RedirectStandardError "$work/owner.log"
    } finally {
        $env:ROCHAIN_OWNER_DIGEST = $prev
    }
    if ($proc.WaitForExit(450)) {
        $proc.Dispose()
        throw 'Owner console could not start. Check that 127.0.0.1:18742 is free.'
    }
    try {
        $protected = ConvertFrom-SecureString (ConvertTo-SecureString $ownerKey -AsPlainText -Force)
        Set-Content -NoNewline -LiteralPath $ownerFile -Value $protected
        Write-Host 'Reopen with Open RoChain.cmd while this launcher is running.'
        Open-RoChainExplorer
    } catch {
        Write-Warning $_.Exception.Message
    }
    return $proc
}

$ownerProcess = $null
$original = @{}
foreach ($name in 'GOTOOLCHAIN','GOROOT','PATH','ROCHAIN_DB_PORT','ROCHAIN_HTTP_PORT','ROCHAIN_DB_PASSWORD','ROCHAIN_INTEGRATION') {
    $original[$name] = [Environment]::GetEnvironmentVariable($name)
}
Push-Location $PSScriptRoot
$cache = Join-Path $PSScriptRoot '.local'
$work = Join-Path $cache "run-$([guid]::NewGuid().ToString('N'))"
$data = Join-Path $work 'data'
$api = Join-Path $work 'rochain.exe'
try {
    New-Item -ItemType Directory -Path $work | Out-Null
    Initialize-RoChainTools $cache
    go.exe build -buildvcs=false -mod=readonly -o $api ./backend/cmd/rochain
    if ($LASTEXITCODE -ne 0) { throw 'Build failed' }
    if ($Action -eq 'demo') {
        $env:PATH = "$HOME\.rokit\bin;$env:PATH"
        $env:ROCHAIN_DB_PORT = Get-FreePort
        do { $env:ROCHAIN_HTTP_PORT = Get-FreePort } while ($env:ROCHAIN_HTTP_PORT -eq $env:ROCHAIN_DB_PORT)
    } else {
        $env:ROCHAIN_DB_PORT ??= '55432'
        $env:ROCHAIN_HTTP_PORT ??= '8080'
    }
    foreach ($port in $env:ROCHAIN_DB_PORT, $env:ROCHAIN_HTTP_PORT) {
        if ($port -notmatch '^[1-9][0-9]{0,4}$' -or [int]$port -gt 65535) { throw 'Invalid local port' }
    }
    $passwordFile = Join-Path $work 'password'
    $env:ROCHAIN_DB_PASSWORD = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
    Set-Content -LiteralPath $passwordFile -Value $env:ROCHAIN_DB_PASSWORD -Encoding ascii
    initdb.exe -D $data -U rochain_local --auth=scram-sha-256 --no-locale -E UTF8 --pwfile=$passwordFile | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Cluster initialization failed' }
    Remove-Item -LiteralPath $passwordFile
    Start-LocalDatabase
    Invoke-DatabaseCommand migrate | Out-Null
    Invoke-DatabaseCommand seed | Out-Null
    Invoke-DatabaseCommand sandbox-keys | Out-Null
    if ($Action -eq 'demo') {
        & "$PSScriptRoot/scripts/demo.ps1"
        return
    }
    if ($Action -eq 'live') {
        $feed = Join-Path $work 'live.exe'
        go.exe build -buildvcs=false -mod=readonly -o $feed ./backend/cmd/live
        if ($LASTEXITCODE) { throw 'Live simulator build failed' }
        $server = Start-Process -FilePath $api -ArgumentList serve -WindowStyle Hidden -PassThru
        try {
            if ($server.WaitForExit(300)) { throw 'API failed to start' }
            $env:ROCHAIN_SIMULATE = 'fresh-sandbox'
            $producer = Start-Process -FilePath $feed -NoNewWindow -PassThru
            try {
                if ($producer.WaitForExit(400)) { throw 'Simulation failed to start' }
                $ownerProcess = Start-OwnerConsole
                while (!$server.WaitForExit(500)) {
                    if ($producer.HasExited -and $producer.ExitCode) { throw 'Simulation interrupted' }
                }
            } finally {
                if (!$producer.HasExited) { $producer.Kill(); $producer.WaitForExit() }
                $producer.Dispose()
            }
        } finally {
            Remove-Item Env:ROCHAIN_SIMULATE -ErrorAction SilentlyContinue
            if (!$server.HasExited) { $server.Kill(); $server.WaitForExit() }
            $server.Dispose()
        }
        return
    }
    $ownerProcess = Start-OwnerConsole
    Write-Host "Disposable server credentials in $work\keys.json"
    Write-Host 'Disposable sandbox. Press Ctrl+C to stop and discard this run.'
    & $api serve
    if ($LASTEXITCODE -ne 0) { throw 'API stopped unexpectedly' }
} finally {
    try {
        if ($null -ne $ownerProcess) {
            if (!$ownerProcess.HasExited) { Stop-Process -InputObject $ownerProcess; $ownerProcess.WaitForExit() }
            $ownerProcess.Dispose()
            Remove-Item -LiteralPath $ownerFile -Force -ErrorAction SilentlyContinue
        }
        if (Test-Path -LiteralPath "$data\postmaster.pid") { Stop-LocalDatabase }
        if (Test-Path -LiteralPath $work) {
            $target = (Resolve-Path -LiteralPath $work).Path
            if ((Split-Path $target) -ne $cache -or (Split-Path $target -Leaf) -notmatch '^run-[a-f0-9]{32}$') {
                throw "Unexpected sandbox directory $target"
            }
            Remove-Item -LiteralPath $target -Recurse -Force
        }
    } finally {
        Pop-Location
        foreach ($name in $original.Keys) {
            if ($null -eq $original[$name]) {
                Remove-Item -LiteralPath "Env:$name" -ErrorAction SilentlyContinue
            } else {
                [Environment]::SetEnvironmentVariable($name, $original[$name])
            }
        }
    }
}
