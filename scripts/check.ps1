$ErrorActionPreference = "Stop"

$env:GOTOOLCHAIN = "go1.26.12"
$portableMinGW = "C:\Users\swati\AppData\Local\Temp\caddy\opencode\mingw\mingw64\bin"
if (Test-Path $portableMinGW) {
    $env:PATH = "$portableMinGW;$env:PATH"
    $env:CGO_ENABLED = "1"
}

function Invoke-Step([string]$Name, [scriptblock]$Command) {
    Write-Host "==> $Name"
    & $Command
    if ($LASTEXITCODE -ne 0) { throw "$Name failed with exit code $LASTEXITCODE" }
}

Invoke-Step "gofumpt" { gofumpt -w .; gofumpt -l . }
Invoke-Step "go vet" { go vet ./... }
Invoke-Step "golangci-lint" { golangci-lint run }
Invoke-Step "staticcheck" { staticcheck ./... }
Invoke-Step "gosec" { gosec -quiet ./... }
Invoke-Step "govulncheck" { govulncheck ./... }
Invoke-Step "tests and race detector" { go test -race -count=1 ./... }
Invoke-Step "build" { go build ./... }

Write-Host "All quality gates passed."
