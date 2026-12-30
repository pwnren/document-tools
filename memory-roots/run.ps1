$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
if (!(Get-Command go -ErrorAction SilentlyContinue)) {
    Write-Host 'Install Go 1.22 or newer from https://go.dev/dl/ first.'
    exit 1
}
go build -o memoryroots.exe .
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
& .\memoryroots.exe @args
exit $LASTEXITCODE
