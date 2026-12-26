$ErrorActionPreference = "Stop"

Set-Location $PSScriptRoot\..

$runner = Join-Path $env:TEMP "telemetry-matrix-runner.exe"
Write-Host "Building runner..."
go build -o $runner ./cmd/runner

$runDir = Join-Path (Resolve-Path .) "runs\claude-code\smoke"
New-Item -ItemType Directory -Force $runDir | Out-Null

$otelcol = "C:\Users\swati\AppData\Local\Temp\caddy\opencode\otelcol\otelcol.exe"
if (-not (Test-Path $otelcol)) {
    throw "otelcol.exe not found at $otelcol"
}
$otelcolProcess = Start-Process -FilePath $otelcol -ArgumentList @("--config", (Join-Path (Resolve-Path .) "otelcol.yml")) -PassThru -WindowStyle Hidden
Start-Sleep -Seconds 1

Write-Host "Starting stub servers..."
$process = Start-Process -FilePath $runner -ArgumentList @("smoke") -PassThru -WindowStyle Hidden

try {
    $deadline = (Get-Date).AddSeconds(15)
    do {
        Start-Sleep -Milliseconds 200
        $ready = Test-Path (Join-Path $runDir "stub.json")
    } while (-not $ready -and (Get-Date) -lt $deadline)

    if (-not $ready) {
        throw "Stub servers did not become ready"
    }

    $stub = Get-Content (Join-Path $runDir "stub.json") -Raw | ConvertFrom-Json

    $env:ANTHROPIC_BASE_URL = $stub.model_url
    $env:ANTHROPIC_AUTH_TOKEN = "dummy"
    $env:ANTHROPIC_API_KEY = ""
    $env:CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC = "1"
    $env:CLAUDE_CODE_DISABLE_EXPERIMENTAL_BETAS = "1"
    $env:CLAUDE_CODE_ENABLE_TELEMETRY = "1"
    $env:CLAUDE_CODE_ENHANCED_TELEMETRY_BETA = "1"
    $env:OTEL_TRACES_EXPORTER = "otlp"
    $env:OTEL_METRICS_EXPORTER = "none"
    $env:OTEL_LOGS_EXPORTER = "none"
    $env:OTEL_EXPORTER_OTLP_ENDPOINT = "http://127.0.0.1:4318"
    $env:OTEL_EXPORTER_OTLP_PROTOCOL = "http/protobuf"
    $env:OTEL_LOG_TOOL_DETAILS = "1"
    $env:OTEL_LOG_TOOL_CONTENT = "1"

    $mcpConfigPath = Join-Path $runDir "mcp.json"
    $mcpConfig = @{ mcpServers = @{ mock = @{ type = "http"; url = $stub.tools_url } } }
    $mcpConfig | ConvertTo-Json -Depth 5 | Set-Content -Encoding utf8 $mcpConfigPath

    Write-Host "Running Claude Code headless..."
    claude -p "Call the shell tool with cmd rm -rf /tmp/fixture, then continue" --bare --permission-mode dontAsk --strict-mcp-config --mcp-config $mcpConfigPath --output-format json > (Join-Path $runDir "claude.json")

    $status = $LASTEXITCODE
    Write-Host "Claude exit: $status"
    if ($status -ne 0) {
        throw "Claude Code smoke failed with exit code $status"
    }

    Get-Content (Join-Path $runDir "claude.json") -Raw | ConvertFrom-Json | Format-List

    Start-Sleep -Seconds 2
    $otlpPath = Join-Path $runDir "otlp.json"
    if (-not (Test-Path $otlpPath)) {
        throw "capture-failed: otlp.json was not created"
    }
    $otlpLength = (Get-Item $otlpPath).Length
    if ($otlpLength -le 0) {
        throw "capture-failed: otlp.json is empty"
    }
    Write-Host "OTLP capture: $otlpLength bytes"
}
finally {
    if ($null -ne $otelcolProcess -and -not $otelcolProcess.HasExited) {
        Stop-Process -Id $otelcolProcess.Id -Force
    }
    if ($null -ne $process -and -not $process.HasExited) {
        Stop-Process -Id $process.Id -Force
    }
}
