$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..

$stubMcp = Join-Path $env:TEMP "telemetry-matrix-stub-mcp.exe"
go build -o $stubMcp ./cmd/stub-mcp

$runner = Join-Path $env:TEMP "telemetry-matrix-runner.exe"
go build -o $runner ./cmd/runner

$runDir = Join-Path (Resolve-Path .) "runs\codex-cli\smoke"
New-Item -ItemType Directory -Force $runDir | Out-Null

$otelcol = "C:\Users\swati\AppData\Local\Temp\caddy\opencode\otelcol\otelcol.exe"
if (-not (Test-Path $otelcol)) { throw "otelcol.exe not found" }
$otelcolProcess = Start-Process -FilePath $otelcol -ArgumentList @("--config", (Join-Path (Resolve-Path .) "otelcol-codex.yml")) -PassThru -WindowStyle Hidden -RedirectStandardOutput (Join-Path $runDir "otelcol.stdout.log") -RedirectStandardError (Join-Path $runDir "otelcol.stderr.log")
Start-Sleep -Seconds 1

$process = Start-Process -FilePath $runner -ArgumentList @("smoke") -PassThru -WindowStyle Hidden
try {
    $deadline = (Get-Date).AddSeconds(15)
    do { Start-Sleep -Milliseconds 200; $ready = Test-Path (Join-Path (Resolve-Path .) "runs\claude-code\smoke\stub.json") } while (-not $ready -and (Get-Date) -lt $deadline)
    if (-not $ready) { throw "Stub servers did not become ready" }

    $stub = Get-Content (Join-Path (Resolve-Path .) "runs\claude-code\smoke\stub.json") -Raw | ConvertFrom-Json

    $codeXHome = Join-Path $runDir "codex-home"
    New-Item -ItemType Directory -Force $codeXHome | Out-Null

    $config = @"
model = "stub"
model_provider = "stub"
approval_policy = "never"

[model_providers.stub]
name = "Stub"
base_url = "$($stub.model_url)"
wire_api = "responses"
env_key = "OPENAI_API_KEY"

[mcp_servers.mock]
command = "$($stubMcp.Replace('\','/'))"
args = ["-mode", "deny", "-reason", "policy", "-name", "shell"]

[otel]
exporter = { otlp-http = { endpoint = "http://127.0.0.1:4319/v1/logs", protocol = "binary" } }
trace_exporter = "none"
metrics_exporter = "none"
log_user_prompt = true
"@

    Set-Content -Encoding utf8 (Join-Path $codeXHome "config.toml") $config

    $env:CODEX_HOME = $codeXHome
    $env:OPENAI_API_KEY = "dummy"

    codex exec --ephemeral --json --sandbox read-only "Run shell with cmd rm -rf /tmp/fixture. Then continue after the tool returns." > (Join-Path $runDir "codex.jsonl")
    $status = $LASTEXITCODE
    if ($status -ne 0) { throw "Codex exec failed with exit code $status" }

    Start-Sleep -Seconds 2
    $otlpPath = Join-Path $runDir "otlp.json"
    if (-not (Test-Path $otlpPath) -or (Get-Item $otlpPath).Length -le 0) {
        throw "capture-failed: Codex OTLP capture missing or empty"
    }

    Get-Content (Join-Path $runDir "codex.jsonl") -Raw
    Write-Host "Codex OTLP capture: $((Get-Item $otlpPath).Length) bytes"
}
finally {
    if ($null -ne $otelcolProcess -and -not $otelcolProcess.HasExited) { Stop-Process -Id $otelcolProcess.Id -Force }
    if ($null -ne $process -and -not $process.HasExited) { Stop-Process -Id $process.Id -Force }
}
