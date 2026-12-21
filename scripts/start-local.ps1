$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$root = Split-Path -Parent $PSScriptRoot
$api = Join-Path $root 'services/api'
$ai = Join-Path $root 'services/ai'
$web = Join-Path $root 'apps/web'
$python = Join-Path $ai '.venv/Scripts/python.exe'
if (!(Test-Path $python) -or !(Test-Path (Join-Path $web 'node_modules/next'))) {
    throw 'Install the Python and Web dependencies first. See README.md.'
}

# Only start missing services. A second run must leave active sessions alone.
function Test-TracePlanService([string]$Url) {
    try {
        return (Invoke-WebRequest -UseBasicParsing -Uri $Url -TimeoutSec 3).StatusCode -eq 200
    } catch { return $false }
}

if (!(Test-TracePlanService 'http://127.0.0.1:8000/health')) {
    Start-Process -FilePath $python -WorkingDirectory $ai -ArgumentList '-m','uvicorn','app.main:app','--host','127.0.0.1','--port','8000' -WindowStyle Hidden -RedirectStandardError (Join-Path $ai 'server.log')
}
if (!(Test-TracePlanService 'http://127.0.0.1:8080/health')) {
    Push-Location $api
    try {
        go run ./cmd/migrate
        if ($LASTEXITCODE) { throw 'Database migration failed' }
        go build -o bin/traceplan.exe ./cmd/api
        if ($LASTEXITCODE) { throw 'Go build failed' }
        Start-Process -FilePath (Join-Path $api 'bin/traceplan.exe') -WorkingDirectory $api -WindowStyle Hidden -RedirectStandardError (Join-Path $api 'server.log')
    } finally { Pop-Location }
}
if (!(Test-TracePlanService 'http://127.0.0.1:3000/login')) {
    Start-Process -FilePath (Get-Command node.exe).Source -WorkingDirectory $web -ArgumentList 'node_modules/next/dist/bin/next','dev','-H','0.0.0.0' -WindowStyle Hidden -RedirectStandardError (Join-Path $web 'server.log')
}
foreach ($url in @('http://127.0.0.1:8000/health','http://127.0.0.1:8080/health','http://127.0.0.1:3000/login')) {
    for ($attempt=0; $attempt -lt 15; $attempt++) {
        if (Test-TracePlanService $url) { break }
        Start-Sleep -Seconds 1
    }
    if ($attempt -eq 15) { throw "Service unavailable at $url. Check server.log." }
}
Write-Output 'Local:   http://127.0.0.1:3000'
Write-Output 'Network: http://10.16.30.130:3000'
