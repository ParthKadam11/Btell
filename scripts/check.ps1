$ErrorActionPreference = "Stop"

$env:GOTOOLCHAIN = "go1.26.12"

function Invoke-Step([string]$Name, [scriptblock]$Command) {
    Write-Host "==> $Name"
    & $Command
    if ($LASTEXITCODE -ne 0) { throw "$Name failed with exit code $LASTEXITCODE" }
}

$compiler = Get-Command gcc -ErrorAction SilentlyContinue
if (-not $compiler) { $compiler = Get-Command clang -ErrorAction SilentlyContinue }
$raceOK = $false
if ($compiler) {
    $env:CGO_ENABLED = "1"
    $probe = Join-Path ([System.IO.Path]::GetTempPath()) "btell-race-probe.test.exe"
    go test -race -c -o $probe ./internal/checks
    if ($LASTEXITCODE -eq 0) {
        $raceOK = $true
        Remove-Item $probe -ErrorAction SilentlyContinue
    } else {
        Write-Host "The C compiler cannot build the race detector; running tests without it."
        $env:CGO_ENABLED = "0"
    }
} else {
    Write-Host "No C compiler found; running tests without the race detector."
    $env:CGO_ENABLED = "0"
}

Invoke-Step "gofumpt" {
    gofumpt -w .
    $unformatted = gofumpt -l .
    if ($unformatted) { throw "gofumpt found unformatted files:`n$unformatted" }
}
Invoke-Step "go vet" { go vet ./... }
Invoke-Step "golangci-lint" { golangci-lint run }
Invoke-Step "staticcheck" { staticcheck ./... }
Invoke-Step "gosec" { gosec -quiet ./... }
Invoke-Step "govulncheck" { govulncheck ./... }
if ($raceOK) {
    Invoke-Step "tests and race detector" { go test -race -count=1 ./... }
} else {
    Invoke-Step "tests" { go test -count=1 ./... }
}
Invoke-Step "build" { go build ./... }

Write-Host "All quality gates passed."
