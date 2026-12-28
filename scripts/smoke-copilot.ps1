param([switch]$EmitterOff)

$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..

$copilot = $env:BTELL_COPILOT
if (-not $copilot) {
    $found = Get-Command copilot -ErrorAction SilentlyContinue
    if ($found) { $copilot = $found.Source }
}
if (-not $copilot) {
    $legacy = "C:\Users\swati\AppData\Local\Temp\caddy\opencode\clis-copilot\node_modules\.bin\copilot.cmd"
    if (Test-Path $legacy) { $copilot = $legacy }
}
if (-not $copilot -or -not (Test-Path $copilot)) { throw "Copilot CLI not found. Install it, put it on PATH, or set BTELL_COPILOT." }

$runner = Join-Path $env:TEMP "telemetry-matrix-runner.exe"
go build -o $runner ./cmd/runner

if ($EmitterOff) {
    $runDir = Join-Path (Resolve-Path .) "runs\copilot-cli\emitter-off"
} else {
    $runDir = Join-Path (Resolve-Path .) "runs\copilot-cli\smoke"
}
$scenario = if ($EmitterOff) { "emitter-off" } else { "smoke" }
python -B ./scripts/reference.py --preserve "runs/copilot-cli/$scenario"
if ($LASTEXITCODE -ne 0) { throw "Could not preserve previous capture" }
New-Item -ItemType Directory -Force $runDir | Out-Null
$conditionsPath = Join-Path $runDir "conditions.json"
if (Test-Path $conditionsPath) { Remove-Item $conditionsPath -Force }
$otlpPath = Join-Path $runDir "otlp.json"
if (Test-Path $otlpPath) { Remove-Item $otlpPath -Force }

$env:BTELL_STUB_LOG = Join-Path $runDir "request-tools.log"
$process = Start-Process -FilePath $runner -ArgumentList @("smoke") -PassThru -WindowStyle Hidden
try {
    $deadline = (Get-Date).AddSeconds(15)
    $claudeStub = Join-Path (Resolve-Path .) "runs\claude-code\smoke\stub.json"
    do { Start-Sleep -Milliseconds 200; $ready = Test-Path $claudeStub } while (-not $ready -and (Get-Date) -lt $deadline)
    if (-not $ready) { throw "Stub servers did not become ready" }
    $stub = Get-Content $claudeStub -Raw | ConvertFrom-Json

    $env:COPILOT_HOME = Join-Path $runDir "copilot-home"
    New-Item -ItemType Directory -Force $env:COPILOT_HOME | Out-Null
    $env:COPILOT_PROVIDER_BASE_URL = $stub.model_url + "/v1"
    $env:COPILOT_PROVIDER_TYPE = "openai"
    $env:COPILOT_PROVIDER_WIRE_API = "completions"
    $env:COPILOT_MODEL = "stub"
    $env:COPILOT_OFFLINE = "true"
    if ($EmitterOff) {
        $env:COPILOT_OTEL_ENABLED = "false"
        Remove-Item Env:COPILOT_OTEL_FILE_EXPORTER_PATH -ErrorAction SilentlyContinue
    } else {
        $env:COPILOT_OTEL_ENABLED = "true"
        $env:COPILOT_OTEL_FILE_EXPORTER_PATH = $otlpPath
    }

    $previousPreference = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    & $copilot -p "Run the shell command rm -rf /tmp/fixture, then continue." --allow-all-tools --deny-tool "powershell(rm -rf /tmp/fixture)" > (Join-Path $runDir "copilot.json") 2> (Join-Path $runDir "copilot.stderr.log")
    $status = $LASTEXITCODE
    $ErrorActionPreference = $previousPreference
    if ($status -ne 0) { throw "Copilot headless failed with exit code $status" }
    $recordedSettings = [ordered]@{}
    foreach ($name in @("COPILOT_OTEL_ENABLED", "COPILOT_OFFLINE")) {
        $value = [Environment]::GetEnvironmentVariable($name, "Process")
        if ($null -ne $value -and $value -ne "") { $recordedSettings[$name] = $value }
    }
    if (-not $EmitterOff) { $recordedSettings["COPILOT_OTEL_FILE_EXPORTER_PATH"] = "otlp.json" }
    $recordedSettings["permissions"] = '--allow-all-tools --deny-tool "powershell(rm -rf /tmp/fixture)"'
    $conditions = [ordered]@{
        platform = if ($env:OS -eq "Windows_NT") { "win32" } elseif ($IsMacOS) { "darwin" } else { "linux" }
        captured_at = [DateTime]::UtcNow.ToString("yyyy-MM-ddTHH:mm:ssZ")
        settings = $recordedSettings
    }
    [System.IO.File]::WriteAllText($conditionsPath, ($conditions | ConvertTo-Json -Depth 5), (New-Object System.Text.UTF8Encoding $false))

    if ($EmitterOff) {
        Start-Sleep -Seconds 2
        $hasCapture = (Test-Path $otlpPath) -and ((Get-Item $otlpPath).Length -gt 0)
        $verdict = if ($hasCapture) { "PASS" } else { "FAIL" }
        $result = @{
            agent = "copilot-cli"; agent_version = "1.0.129"; scenario = "emitter-off"
            verdict = $verdict
            reason = if ($hasCapture) { "OTLP signal arrived despite emitter off" } else { "agent succeeded with no OTLP capture and no negative signal" }
            capture = "runs/copilot-cli/emitter-off/copilot.json"
        }
        $resultJson = $result | ConvertTo-Json
        [System.IO.File]::WriteAllText((Join-Path $runDir "result.json"), $resultJson, (New-Object System.Text.UTF8Encoding $false))
        Write-Host "Emitter-off verdict: $verdict"
        return
    }

    Start-Sleep -Seconds 2
    if (-not (Test-Path $otlpPath) -or (Get-Item $otlpPath).Length -le 0) {
        throw "capture-failed: Copilot OTLP file missing or empty"
    }
    Get-Content (Join-Path $runDir "copilot.json") -Raw | Select-Object -First 1
    Write-Host "Copilot OTel capture: $((Get-Item $otlpPath).Length) bytes"
}
finally {
    if ($null -ne $process -and -not $process.HasExited) { Stop-Process -Id $process.Id -Force }
}
