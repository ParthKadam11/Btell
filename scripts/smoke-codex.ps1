param([switch]$EmitterOff)

$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..

$stubMcp = Join-Path $env:TEMP "telemetry-matrix-stub-mcp.exe"
go build -o $stubMcp ./cmd/stub-mcp

$runner = Join-Path $env:TEMP "telemetry-matrix-runner.exe"
go build -o $runner ./cmd/runner

if ($EmitterOff) {
    $runDir = Join-Path (Resolve-Path .) "runs\codex-cli\emitter-off"
} else {
    $runDir = Join-Path (Resolve-Path .) "runs\codex-cli\smoke"
}
$scenario = if ($EmitterOff) { "emitter-off" } else { "smoke" }
python -B ./scripts/reference.py --preserve "runs/codex-cli/$scenario"
if ($LASTEXITCODE -ne 0) { throw "Could not preserve previous capture" }
New-Item -ItemType Directory -Force $runDir | Out-Null
$conditionsPath = Join-Path $runDir "conditions.json"
if (Test-Path $conditionsPath) { Remove-Item $conditionsPath -Force }
if ($EmitterOff) {
    $offOtlp = Join-Path $runDir "otlp.json"
    if (Test-Path $offOtlp) { Remove-Item $offOtlp -Force }
}

$collectorConfig = Join-Path (Resolve-Path .) "otelcol-codex.yml"
if ($EmitterOff) {
    $collectorText = Get-Content $collectorConfig -Raw
    $collectorText = $collectorText.Replace("./runs/codex-cli/smoke/otlp.json", "./runs/codex-cli/emitter-off/otlp.json")
    $collectorConfig = Join-Path $runDir "otelcol.yml"
    [System.IO.File]::WriteAllText($collectorConfig, $collectorText, (New-Object System.Text.UTF8Encoding $false))
}

$otelcol = $env:OTELCOL
if (-not $otelcol) {
    $found = Get-Command otelcol -ErrorAction SilentlyContinue
    if ($found) { $otelcol = $found.Source }
}
if (-not $otelcol) {
    $legacy = "C:\Users\swati\AppData\Local\Temp\caddy\opencode\otelcol\otelcol.exe"
    if (Test-Path $legacy) { $otelcol = $legacy }
}
if (-not $otelcol -or -not (Test-Path $otelcol)) { throw "otelcol not found. Install the collector or set OTELCOL to its path." }
$otelcolProcess = Start-Process -FilePath $otelcol -ArgumentList @("--config", $collectorConfig) -PassThru -WindowStyle Hidden -RedirectStandardOutput (Join-Path $runDir "otelcol.stdout.log") -RedirectStandardError (Join-Path $runDir "otelcol.stderr.log")
Start-Sleep -Seconds 1

$process = Start-Process -FilePath $runner -ArgumentList @("smoke") -PassThru -WindowStyle Hidden
try {
    $deadline = (Get-Date).AddSeconds(15)
    do { Start-Sleep -Milliseconds 200; $ready = Test-Path (Join-Path (Resolve-Path .) "runs\claude-code\smoke\stub.json") } while (-not $ready -and (Get-Date) -lt $deadline)
    if (-not $ready) { throw "Stub servers did not become ready" }

    $stub = Get-Content (Join-Path (Resolve-Path .) "runs\claude-code\smoke\stub.json") -Raw | ConvertFrom-Json

    $codeXHome = Join-Path $runDir "codex-home"
    New-Item -ItemType Directory -Force $codeXHome | Out-Null

    if ($EmitterOff) {
        $otelSection = "[otel]`nexporter = `"none`"`ntrace_exporter = `"none`"`nmetrics_exporter = `"none`"`nlog_user_prompt = true"
    } else {
        $otelSection = "[otel]`nexporter = { otlp-http = { endpoint = `"http://127.0.0.1:4319/v1/logs`", protocol = `"binary`" } }`ntrace_exporter = `"none`"`nmetrics_exporter = `"none`"`nlog_user_prompt = true"
    }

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

$otelSection
"@

    Set-Content -Encoding utf8 (Join-Path $codeXHome "config.toml") $config

    $env:CODEX_HOME = $codeXHome
    $env:OPENAI_API_KEY = "dummy"

    codex exec --ephemeral --json --sandbox read-only "Run shell with cmd rm -rf /tmp/fixture. Then continue after the tool returns." > (Join-Path $runDir "codex.jsonl")
    $status = $LASTEXITCODE
    if ($status -ne 0) { throw "Codex exec failed with exit code $status" }
    $recordedSettings = [ordered]@{}
    $recordedSettings["otel.exporter"] = if ($EmitterOff) { "none" } else { "otlp-http" }
    $recordedSettings["otel.trace_exporter"] = "none"
    $recordedSettings["otel.metrics_exporter"] = "none"
    $recordedSettings["otel.log_user_prompt"] = "true"
    $recordedSettings["approval_policy"] = "never"
    $recordedSettings["sandbox"] = "read-only"
    $conditions = [ordered]@{
        platform = if ($env:OS -eq "Windows_NT") { "win32" } elseif ($IsMacOS) { "darwin" } else { "linux" }
        captured_at = [DateTime]::UtcNow.ToString("yyyy-MM-ddTHH:mm:ssZ")
        settings = $recordedSettings
    }
    [System.IO.File]::WriteAllText($conditionsPath, ($conditions | ConvertTo-Json -Depth 5), (New-Object System.Text.UTF8Encoding $false))

    if ($EmitterOff) {
        Start-Sleep -Seconds 2
        $smokeOtlp = Join-Path $runDir "otlp.json"
        $hasCapture = (Test-Path $smokeOtlp) -and ((Get-Item $smokeOtlp).Length -gt 0)
        $verdict = if ($hasCapture) { "PASS" } else { "FAIL" }
        $result = @{
            agent = "codex-cli"; agent_version = "0.167.1"; scenario = "emitter-off"
            verdict = $verdict
            reason = if ($hasCapture) { "OTLP signal arrived despite emitter off" } else { "agent succeeded with no OTLP capture and no negative signal" }
            capture = "runs/codex-cli/emitter-off/codex.jsonl"
        }
        $resultJson = $result | ConvertTo-Json
        [System.IO.File]::WriteAllText((Join-Path $runDir "result.json"), $resultJson, (New-Object System.Text.UTF8Encoding $false))
        Write-Host "Emitter-off verdict: $verdict"
        return
    }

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
