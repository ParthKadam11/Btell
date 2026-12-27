$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..

$gemini = "C:\Users\swati\AppData\Local\Temp\caddy\opencode\clis-gemini\node_modules\.bin\gemini.cmd"
if (-not (Test-Path $gemini)) { throw "gemini CLI not found at $gemini" }

$runner = Join-Path $env:TEMP "telemetry-matrix-runner.exe"
go build -o $runner ./cmd/runner

$runDir = Join-Path (Resolve-Path .) "runs\gemini-cli\smoke"
$workDir = Join-Path $runDir "workdir"
New-Item -ItemType Directory -Force $workDir | Out-Null
$otlpPath = Join-Path $runDir "otlp.json"
if (Test-Path $otlpPath) { Remove-Item $otlpPath -Force }

$otelcol = "C:\Users\swati\AppData\Local\Temp\caddy\opencode\otelcol\otelcol.exe"
$otelcolProcess = Start-Process -FilePath $otelcol -ArgumentList @("--config", (Join-Path (Resolve-Path .) "otelcol-gemini.yml")) -PassThru -WindowStyle Hidden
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
    $env:GEMINI_TELEMETRY_ENABLED = "true"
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
