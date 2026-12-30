[CmdletBinding()]
param([switch]$NoBrowser)
$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath $PSScriptRoot
$app = 'TimeTrace'
$url = 'http://127.0.0.1:8790'
$expected = 'timetrace-ready'
$exe = Join-Path $PSScriptRoot 'timetrace.exe'
$venv = Join-Path $PSScriptRoot '.venv\Scripts\python.exe'
if (Test-Path -LiteralPath $venv) { $env:TIMETRACE_PYTHON = $venv }
$env:Path = (@($env:Path,[Environment]::GetEnvironmentVariable('Path','Machine'),[Environment]::GetEnvironmentVariable('Path','User'),(Join-Path $env:ProgramFiles 'Go\bin'),(Join-Path $env:LOCALAPPDATA 'Microsoft\WinGet\Links'))) -join ';'
$build = -not (Test-Path -LiteralPath $exe)
if (-not $build) {
    $builtAt = (Get-Item -LiteralPath $exe).LastWriteTimeUtc
    $sources = @((Get-ChildItem -LiteralPath $PSScriptRoot -File | Where-Object { $_.Extension -in '.go','.py' -or $_.Name -eq 'go.mod' })) + @(Get-ChildItem -LiteralPath (Join-Path $PSScriptRoot 'web') -File)
    foreach ($source in $sources) { if ($source.LastWriteTimeUtc -gt $builtAt) { $build = $true; break } }
}
if ($build) {
    & go.exe build -trimpath -o $exe .
    if ($LASTEXITCODE -ne 0) { throw 'Go build failed. Run the installer first.' }
}
if ($NoBrowser) { & $exe; exit $LASTEXITCODE }
function Test-Ready {
    try {
        $request = Invoke-WebRequest -UseBasicParsing -Uri "$url/healthz" -TimeoutSec 2
        return ($request.StatusCode -eq 200 -and [string]$request.Content -eq $expected)
    } catch { return $false }
}
function Open-TimeTraceBrowser {
    $chromePaths = @(
        (Join-Path $env:ProgramFiles 'Google\Chrome\Application\chrome.exe'),
        (Join-Path $env:LOCALAPPDATA 'Google\Chrome\Application\chrome.exe')
    )
    if (${env:ProgramFiles(x86)}) { $chromePaths += (Join-Path ${env:ProgramFiles(x86)} 'Google\Chrome\Application\chrome.exe') }
    try {
        if ($env:TIMETRACE_BROWSER) {
            Start-Process -FilePath $env:TIMETRACE_BROWSER -ArgumentList $url
            Write-Host "Opening $url using $env:TIMETRACE_BROWSER"
            return
        }
        foreach ($chrome in $chromePaths) {
            if (Test-Path -LiteralPath $chrome) {
                Start-Process -FilePath $chrome -ArgumentList @('--new-tab', $url)
                Write-Host "Opening $url in Chrome."
                return
            }
        }
        Start-Process $url
        Write-Host "Opening $url in the default browser."
    } catch {
        Write-Warning "Browser could not be opened: $_. Open $url manually."
    }
}
if (Test-Ready) { Write-Host "$app is already running at $url"; Open-TimeTraceBrowser; return }
$server = Start-Process -FilePath $exe -WorkingDirectory $PSScriptRoot -NoNewWindow -PassThru
try {
    $ready = $false
    for ($i=0; $i -lt 60; $i++) {
        $server.Refresh()
        if ($server.HasExited) { throw "$app exited before it was ready (code $($server.ExitCode))." }
        if (Test-Ready) { $ready = $true;break }
        Start-Sleep -Milliseconds 250
    }
    if (-not $ready) { throw "Timed out waiting for $url" }
    Write-Host "$app HTTP server is ready at $url." -ForegroundColor Green
    Open-TimeTraceBrowser
    Write-Host "Keep PowerShell open. Press Ctrl+C to stop $app."
    while (-not $server.HasExited) { Start-Sleep -Milliseconds 400; $server.Refresh() }
    if ($server.ExitCode -ne 0) { throw "$app exited with code $($server.ExitCode)." }
} finally {
    if (-not $server.HasExited) { Stop-Process -Id $server.Id -ErrorAction SilentlyContinue }
}
