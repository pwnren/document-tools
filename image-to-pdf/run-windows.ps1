<#
.SYNOPSIS
    Builds and launches Image to PDF on Windows.
.DESCRIPTION
    Finds image_to_pdf_v3.go (or image_to_pdf.go) alongside this script,
    builds bin\image-to-pdf.exe when needed, and opens the local GUI.
.PARAMETER Source
    Optional path to an alternate Go source file, relative to this script.
.PARAMETER Rebuild
    Force a fresh build even if the executable is current.
.PARAMETER BuildOnly
    Compile without starting the application.
.PARAMETER SelfTest
    Run the converter's built-in PDF and Save As smoke tests.
.EXAMPLE
    .\run-windows.ps1
.EXAMPLE
    .\run-windows.ps1 -Rebuild -SelfTest
#>
[CmdletBinding()]
param(
    [string]$Source,
    [switch]$Rebuild,
    [switch]$BuildOnly,
    [switch]$SelfTest
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

try {
    $root = $PSScriptRoot
    $binDir = Join-Path $root 'bin'
    $exe = Join-Path $binDir 'image-to-pdf.exe'
    $sourcePath = $null

    if ($Source) {
        if (-not [System.IO.Path]::IsPathRooted($Source)) {
            $Source = Join-Path $root $Source
        }
        if (-not (Test-Path -LiteralPath $Source -PathType Leaf)) {
            throw "Go source file not found: $Source"
        }
        $sourcePath = (Resolve-Path -LiteralPath $Source).Path
    } else {
        foreach ($name in @('image_to_pdf_v3.go', 'image_to_pdf.go', 'main.go')) {
            $candidate = Join-Path $root $name
            if (Test-Path -LiteralPath $candidate -PathType Leaf) {
                $sourcePath = $candidate
                break
            }
        }
    }

    $needsBuild = $Rebuild.IsPresent -or (-not (Test-Path -LiteralPath $exe -PathType Leaf))
    if ($sourcePath -and (Test-Path -LiteralPath $exe -PathType Leaf)) {
        $needsBuild = $needsBuild -or (
            (Get-Item -LiteralPath $sourcePath).LastWriteTimeUtc -gt
            (Get-Item -LiteralPath $exe).LastWriteTimeUtc
        )
    }

    if ($needsBuild) {
        if (-not $sourcePath) {
            throw 'Put image_to_pdf_v3.go next to run-windows.ps1, then run the script again.'
        }
        $goCmd = Get-Command 'go.exe' -CommandType Application -ErrorAction SilentlyContinue
        if (-not $goCmd) {
            throw 'Go is required to build this application. Install it from https://go.dev/dl/ and reopen PowerShell.'
        }

        New-Item -ItemType Directory -Path $binDir -Force | Out-Null
        $tempExe = Join-Path $binDir ("image-to-pdf-build-" + $PID + ".exe")
        try {
            Write-Host "Building Image to PDF from $sourcePath..."
            $goPath = $goCmd.Source
            & $goPath build -trimpath -o $tempExe $sourcePath
            if ($LASTEXITCODE -ne 0 -or -not (Test-Path -LiteralPath $tempExe -PathType Leaf)) {
                throw 'Go build failed. Review the compiler output above.'
            }
            Move-Item -LiteralPath $tempExe -Destination $exe -Force
        } finally {
            if (Test-Path -LiteralPath $tempExe -PathType Leaf) {
                Remove-Item -LiteralPath $tempExe -Force
            }
        }
        Write-Host "Built: $exe" -ForegroundColor Green
    } else {
        Write-Host "Using existing executable: $exe"
    }

    if ($SelfTest) {
        & $exe -self-test
        if ($LASTEXITCODE -ne 0) {
            throw "Self-test failed (exit code $LASTEXITCODE)."
        }
        exit 0
    }

    if ($BuildOnly) {
        exit 0
    }

    if (-not (Get-Command 'magick.exe' -CommandType Application -ErrorAction SilentlyContinue)) {
        Write-Warning 'ImageMagick (magick.exe) is not on PATH. PNG, JPEG and GIF still work; WebP/BMP/TIFF need ImageMagick.'
    }

    Write-Host 'Launching the local browser interface. Keep this PowerShell window open.'
    & $exe -gui
    if ($LASTEXITCODE -ne 0) {
        throw "Application exited with code $LASTEXITCODE."
    }
} catch {
    Write-Error $_.Exception.Message -ErrorAction Continue
    exit 1
}
