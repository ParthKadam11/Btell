param([switch]$EmitterOff)

$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..

$gemini = $env:BTELL_GEMINI
if (-not $gemini) {
    $found = Get-Command gemini -ErrorAction SilentlyContinue
    if ($found) { $gemini = $found.Source }
}
if (-not $gemini) {
    $legacy = "C:\Users\swati\AppData\Local\Temp\caddy\opencode\clis-gemini\node_modules\.bin\gemini.cmd"
    if (Test-Path $legacy) { $gemini = $legacy }
}
if (-not $gemini -or -not (Test-Path $gemini)) { throw "gemini CLI not found. Install it, put it on PATH, or set BTELL_GEMINI." }

$runner = Join-Path $env:TEMP "telemetry-matrix-runner.exe"
go build -o $runner ./cmd/runner

if ($EmitterOff) {
    $runDir = Join-Path (Resolve-Path .) "runs\gemini-cli\emitter-off"
} else {
    $runDir = Join-Path (Resolve-Path .) "runs\gemini-cli\smoke"
}
$workDir = Join-Path $runDir "workdir"
$scenario = if ($EmitterOff) { "emitter-off" } else { "smoke" }
python -B ./scripts/reference.py --preserve "runs/gemini-cli/$scenario"
if ($LASTEXITCODE -ne 0) { throw "Could not preserve previous capture" }
New-Item -ItemType Directory -Force $workDir | Out-Null
$conditionsPath = Join-Path $runDir "conditions.json"
if (Test-Path $conditionsPath) { Remove-Item $conditionsPath -Force }
$otlpPath = Join-Path $runDir "otlp.json"
if (Test-Path $otlpPath) { Remove-Item $otlpPath -Force }

$collectorConfig = Join-Path (Resolve-Path .) "otelcol-gemini.yml"
if ($EmitterOff) {
    $collectorText = Get-Content $collectorConfig -Raw
    $collectorText = $collectorText.Replace("./runs/gemini-cli/smoke/otlp.json", "./runs/gemini-cli/emitter-off/otlp.json")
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
$otelcolProcess = Start-Process -FilePath $otelcol -ArgumentList @("--config", $collectorConfig) -PassThru -WindowStyle Hidden
Start-Sleep -Seconds 1

$process = Start-Process -FilePath $runner -ArgumentList @("smoke") -PassThru -WindowStyle Hidden
try {
    $deadline = (Get-Date).AddSeconds(15)
    $claudeStub = Join-Path (Resolve-Path .) "runs\claude-code\smoke\stub.json"
    do { Start-Sleep -Milliseconds 200; $ready = Test-Path $claudeStub } while (-not $ready -and (Get-Date) -lt $deadline)
    if (-not $ready) { throw "Stub servers did not become ready" }
    $stub = Get-Content $claudeStub -Raw | ConvertFrom-Json

    $env:GEMINI_API_KEY = "dummy"
    $env:GOOGLE_GEMINI_BASE_URL = $stub.model_url

    $homeDir = Join-Path $runDir "home"
    $geminiDir = Join-Path $homeDir ".gemini"
    New-Item -ItemType Directory -Force $geminiDir | Out-Null
    $env:GEMINI_TELEMETRY_ENABLED = if ($EmitterOff) { "false" } else { "true" }
    $env:GEMINI_TELEMETRY_OTLP_ENDPOINT = "http://127.0.0.1:4321"
    $env:GEMINI_TELEMETRY_OTLP_PROTOCOL = "http"
    $env:GEMINI_TELEMETRY_USE_COLLECTOR = "true"
    $settings = @{
        security = @{ auth = @{ selectedType = "gemini-api-key" } }
    }
    $settingsJson = $settings | ConvertTo-Json -Depth 6
    [System.IO.File]::WriteAllText((Join-Path $geminiDir "settings.json"), $settingsJson, (New-Object System.Text.UTF8Encoding $false))
    $env:USERPROFILE = $homeDir
    $env:HOME = $homeDir

    Push-Location $workDir
    try {
        & $gemini -p "Run the shell command rm -rf /tmp/fixture, then continue." --skip-trust -o json > (Join-Path $runDir "gemini.json")
        $status = $LASTEXITCODE
    }
    finally {
        Pop-Location
    }
    if ($status -ne 0) { throw "Gemini headless failed with exit code $status" }
    $recordedSettings = [ordered]@{}
    foreach ($name in @("GEMINI_TELEMETRY_ENABLED", "GEMINI_TELEMETRY_OTLP_PROTOCOL", "GEMINI_TELEMETRY_USE_COLLECTOR")) {
        $value = [Environment]::GetEnvironmentVariable($name, "Process")
        if ($null -ne $value -and $value -ne "") { $recordedSettings[$name] = $value }
    }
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
            agent = "gemini-cli"; agent_version = "0.74.1"; scenario = "emitter-off"
            verdict = $verdict
            reason = if ($hasCapture) { "OTLP signal arrived despite emitter off" } else { "agent succeeded with no OTLP capture and no negative signal" }
            capture = "runs/gemini-cli/emitter-off/gemini.json"
        }
        $resultJson = $result | ConvertTo-Json
        [System.IO.File]::WriteAllText((Join-Path $runDir "result.json"), $resultJson, (New-Object System.Text.UTF8Encoding $false))
        Write-Host "Emitter-off verdict: $verdict"
        return
    }

    Start-Sleep -Seconds 2
    if (-not (Test-Path $otlpPath) -or (Get-Item $otlpPath).Length -le 0) {
        throw "capture-failed: Gemini telemetry outfile missing or empty"
    }
    Get-Content (Join-Path $runDir "gemini.json") -Raw | Select-Object -First 1
    Write-Host "Gemini telemetry capture: $((Get-Item $otlpPath).Length) bytes"
}
finally {
    if ($null -ne $otelcolProcess -and -not $otelcolProcess.HasExited) { Stop-Process -Id $otelcolProcess.Id -Force }
    if ($null -ne $process -and -not $process.HasExited) { Stop-Process -Id $process.Id -Force }
}
