[CmdletBinding()]
param([switch]$NoLaunch)
$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath $PSScriptRoot
function Update-ToolPath {
    $env:Path = (@($env:Path,
        [Environment]::GetEnvironmentVariable('Path','Machine'),
        [Environment]::GetEnvironmentVariable('Path','User'),
        (Join-Path $env:ProgramFiles 'Go\bin'),
        (Join-Path $env:LOCALAPPDATA 'Microsoft\WinGet\Links'),
        (Join-Path $env:LOCALAPPDATA 'Programs\Python\Python312'),
        (Join-Path $env:LOCALAPPDATA 'Programs\Python\Launcher'))) -join ';'
}
function Install-Package([string]$Id) {
    if (-not (Get-Command winget.exe -ErrorAction SilentlyContinue)) {
        throw "Install Windows App Installer (winget), or manually install $Id and rerun."
    }
    & winget.exe install --id $Id --exact --source winget --accept-package-agreements --accept-source-agreements
    if ($LASTEXITCODE -ne 0) { throw "Installation of $Id failed; finish the installer or install it manually and rerun." }
    Update-ToolPath
}
function Find-Python {
    foreach ($cmd in @('py.exe','python.exe')) {
        if (-not (Get-Command $cmd -ErrorAction SilentlyContinue)) { continue }
        try {
            if ($cmd -eq 'py.exe') { $result = & $cmd -3 -c 'import sys; print(sys.executable)' 2>$null }
            else { $result = & $cmd -c 'import sys; print(sys.executable)' 2>$null }
            if ($LASTEXITCODE -eq 0 -and $result -and (Test-Path -LiteralPath ([string]$result))) { return [string]$result }
        } catch { continue }
    }
    return $null
}
Update-ToolPath
if (-not (Get-Command go.exe -ErrorAction SilentlyContinue)) { Install-Package 'GoLang.Go' }

if (-not (Get-Command go.exe -ErrorAction SilentlyContinue)) { throw 'Go was not found. Reopen PowerShell and rerun.' }
& go.exe version
if ($LASTEXITCODE -ne 0) { throw 'Go is unavailable.' }
& go.exe test ./...
if ($LASTEXITCODE -ne 0) { throw 'Go tests failed.' }
& go.exe build -trimpath -o 'timetrace.exe' .
if ($LASTEXITCODE -ne 0) { throw 'Go build failed.' }
Write-Host 'TimeTrace installed.' -ForegroundColor Green
if (-not $NoLaunch) { & (Join-Path $PSScriptRoot 'run.ps1') } else { Write-Host 'Start with .\run.ps1' }
