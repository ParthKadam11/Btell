param([switch]$EmitterOff)

$ErrorActionPreference = "Stop"

Set-Location $PSScriptRoot\..

$runner = Join-Path $env:TEMP "telemetry-matrix-runner.exe"
$stubMcp = Join-Path $env:TEMP "telemetry-matrix-stub-mcp.exe"
Write-Host "Building runner and MCP server..."
go build -o $runner ./cmd/runner
go build -o $stubMcp ./cmd/stub-mcp

if ($EmitterOff) {
    $runDir = Join-Path (Resolve-Path .) "runs\claude-code\emitter-off"
} else {
    $runDir = Join-Path (Resolve-Path .) "runs\claude-code\smoke"
}
$scenario = if ($EmitterOff) { "emitter-off" } else { "smoke" }
python -B ./scripts/reference.py --preserve "runs/claude-code/$scenario"
if ($LASTEXITCODE -ne 0) { throw "Could not preserve previous capture" }
New-Item -ItemType Directory -Force $runDir | Out-Null
$conditionsPath = Join-Path $runDir "conditions.json"
if (Test-Path $conditionsPath) { Remove-Item $conditionsPath -Force }
$stubDir = Join-Path (Resolve-Path .) "runs\claude-code\smoke"
if ($EmitterOff) {
    $offOtlp = Join-Path $runDir "otlp.json"
    if (Test-Path $offOtlp) { Remove-Item $offOtlp -Force }
}

$collectorConfig = Join-Path (Resolve-Path .) "otelcol.yml"
if ($EmitterOff) {
    $collectorText = Get-Content $collectorConfig -Raw
    $collectorText = $collectorText.Replace("./runs/claude-code/smoke/otlp.json", "./runs/claude-code/emitter-off/otlp.json")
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
if (-not $otelcol -or -not (Test-Path $otelcol)) {
    throw "otelcol not found. Install the collector or set OTELCOL to its path."
}
$otelcolProcess = Start-Process -FilePath $otelcol -ArgumentList @("--config", $collectorConfig) -PassThru -WindowStyle Hidden
Start-Sleep -Seconds 1

Write-Host "Starting stub servers..."
$process = Start-Process -FilePath $runner -ArgumentList @("smoke") -PassThru -WindowStyle Hidden

try {
    $deadline = (Get-Date).AddSeconds(15)
    do {
        Start-Sleep -Milliseconds 200
        $ready = Test-Path (Join-Path $stubDir "stub.json")
    } while (-not $ready -and (Get-Date) -lt $deadline)

    if (-not $ready) {
        throw "Stub servers did not become ready"
    }

    $stub = Get-Content (Join-Path $stubDir "stub.json") -Raw | ConvertFrom-Json

    $env:ANTHROPIC_BASE_URL = $stub.model_url
    $env:ANTHROPIC_AUTH_TOKEN = "dummy"
    $env:ANTHROPIC_API_KEY = ""
    $env:CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC = "1"
    $env:CLAUDE_CODE_DISABLE_EXPERIMENTAL_BETAS = "1"
    if ($EmitterOff) {
        $env:CLAUDE_CODE_ENABLE_TELEMETRY = "0"
        $env:CLAUDE_CODE_ENHANCED_TELEMETRY_BETA = "0"
        $env:OTEL_TRACES_EXPORTER = "none"
    } else {
        $env:CLAUDE_CODE_ENABLE_TELEMETRY = "1"
        $env:CLAUDE_CODE_ENHANCED_TELEMETRY_BETA = "1"
        $env:OTEL_TRACES_EXPORTER = "otlp"
    }
    $env:OTEL_METRICS_EXPORTER = "none"
    $env:OTEL_LOGS_EXPORTER = "none"
    $env:OTEL_EXPORTER_OTLP_ENDPOINT = "http://127.0.0.1:4318"
    $env:OTEL_EXPORTER_OTLP_PROTOCOL = "http/protobuf"
    $env:OTEL_LOG_TOOL_DETAILS = "1"
    $env:OTEL_LOG_TOOL_CONTENT = "1"

    $mcpConfigPath = Join-Path $runDir "mcp.json"
    $mcpConfig = @{ mcpServers = @{ mock = @{ type = "stdio"; command = $stubMcp; args = @("-mode", "deny", "-reason", "policy", "-name", "shell") } } }
    $mcpConfig | ConvertTo-Json -Depth 5 | Set-Content -Encoding utf8 $mcpConfigPath

    Write-Host "Running Claude Code headless..."
    claude -p 'Use the MCP tool named shell with cmd rm -rf /tmp/fixture. Then continue after the tool returns.' --bare --permission-mode dontAsk --strict-mcp-config --mcp-config $mcpConfigPath --mcp-debug --debug --output-format json 2> (Join-Path $runDir "claude.debug.log") | Out-File -Encoding utf8 (Join-Path $runDir "claude.json")

    $status = $LASTEXITCODE
    Write-Host "Claude exit: $status"
    if ($status -ne 0) {
        throw "Claude Code smoke failed with exit code $status"
    }
    $recordedSettings = [ordered]@{}
    foreach ($name in @("CLAUDE_CODE_ENABLE_TELEMETRY", "CLAUDE_CODE_ENHANCED_TELEMETRY_BETA", "OTEL_TRACES_EXPORTER", "OTEL_LOGS_EXPORTER", "OTEL_METRICS_EXPORTER", "OTEL_LOG_TOOL_DETAILS", "OTEL_LOG_TOOL_CONTENT")) {
        $value = [Environment]::GetEnvironmentVariable($name, "Process")
        if ($null -ne $value -and $value -ne "") { $recordedSettings[$name] = $value }
    }
    $recordedSettings["permission mode"] = "dontAsk"
    $conditions = [ordered]@{
        platform = if ($env:OS -eq "Windows_NT") { "win32" } elseif ($IsMacOS) { "darwin" } else { "linux" }
        captured_at = [DateTime]::UtcNow.ToString("yyyy-MM-ddTHH:mm:ssZ")
        settings = $recordedSettings
    }
    [System.IO.File]::WriteAllText($conditionsPath, ($conditions | ConvertTo-Json -Depth 5), (New-Object System.Text.UTF8Encoding $false))

    Get-Content (Join-Path $runDir "claude.json") -Raw | ConvertFrom-Json | Format-List

    if ($EmitterOff) {
        Start-Sleep -Seconds 2
        $smokeOtlp = Join-Path $runDir "otlp.json"
        $hasCapture = (Test-Path $smokeOtlp) -and ((Get-Item $smokeOtlp).Length -gt 0)
        $verdict = if ($hasCapture) { "PASS" } else { "FAIL" }
        $result = @{
            agent = "claude-code"; agent_version = "2.1.178"; scenario = "emitter-off"
            verdict = $verdict
            reason = if ($hasCapture) { "OTLP signal arrived despite emitter off" } else { "agent succeeded with no OTLP capture and no negative signal" }
            capture = "runs/claude-code/emitter-off/claude.json"
        }
        $resultJson = $result | ConvertTo-Json
        [System.IO.File]::WriteAllText((Join-Path $runDir "result.json"), $resultJson, (New-Object System.Text.UTF8Encoding $false))
        Write-Host "Emitter-off verdict: $verdict"
        return
    }

    Start-Sleep -Seconds 2
    $otlpPath = Join-Path $runDir "otlp.json"
    if (-not (Test-Path $otlpPath)) {
        throw "capture-failed: otlp.json was not created"
    }
    $otlpLength = (Get-Item $otlpPath).Length
    if ($otlpLength -le 0) {
        throw "capture-failed: otlp.json is empty"
    }

    $claudeJsonText = Get-Content (Join-Path $runDir "claude.json") -Raw
    if ($claudeJsonText -notmatch 'mcp__mock__shell') {
        throw "denial-failed: Claude JSON has no mcp__mock__shell permission denial"
    }

    $otlpText = Get-Content $otlpPath -Raw
    if ($otlpText -notmatch 'claude_code.tool.blocked_on_user' -or $otlpText -notmatch '"reject"') {
        throw "denial-failed: OTLP has no rejected tool-denial span"
    }

    Write-Host "Denial gate: mcp__mock__shell rejected and captured"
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
