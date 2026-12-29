param([switch]$Browser)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$python = Join-Path $root 'services/ai/.venv/Scripts/python.exe'
$previous = $env:TRACEPLAN_TEST_DATABASE_URL
$browserFlag = $env:TRACEPLAN_BROWSER_TEST
Push-Location $root
try {
    # 测试使用单独的事务，不启动或重置数据库，也不打印连接串。
    if (!$previous) {
        $env:TRACEPLAN_TEST_DATABASE_URL = (Get-Content services/api/.env | Where-Object { $_ -like 'DATABASE_URL=*' }) -replace '^DATABASE_URL=', ''
    }
    if (!$env:TRACEPLAN_TEST_DATABASE_URL) { throw 'Missing test database' }
    $env:TRACEPLAN_BROWSER_TEST = if ($Browser) { '1' } else { '0' }
    $health = Invoke-RestMethod http://127.0.0.1:8000/health -TimeoutSec 5
    if (!$health.ok) { throw 'Start the local AI service first' }
    if ($Browser) {
        node -e "require.resolve('playwright')"
        if ($LASTEXITCODE) { throw 'Node must resolve playwright' }
        Invoke-WebRequest -UseBasicParsing http://127.0.0.1:3000/login -TimeoutSec 15 | Out-Null
    }
    Set-Location (Join-Path $root 'services/ai')
    & $python -m unittest discover -s tests
    if ($LASTEXITCODE) { throw 'Python tests failed' }
    Set-Location $root
    & $python evals/retrieval.py --strict
    if ($LASTEXITCODE) { throw 'Retrieval evaluation failed' }
    & $python evals/run_cases.py
    if ($LASTEXITCODE) { throw 'Impact prediction failed' }
    & $python evals/score.py evals/predictions.local.jsonl --strict
    if ($LASTEXITCODE) { throw 'Impact evaluation failed' }
    node scripts/graph-preview.test.mjs
    if ($LASTEXITCODE) { throw 'Graph preview tests failed' }
    Set-Location (Join-Path $root 'apps/web')
    npm.cmd run typecheck
    if ($LASTEXITCODE) { throw 'TypeScript checks failed' }
    Set-Location (Join-Path $root 'services/api')
    go test ./... -count=1
    if ($LASTEXITCODE) { throw 'Go integration tests failed' }
    Write-Output "Demo checks passed. Browser enabled = $Browser"
} finally {
    $env:TRACEPLAN_TEST_DATABASE_URL = $previous
    $env:TRACEPLAN_BROWSER_TEST = $browserFlag
    Pop-Location
}
