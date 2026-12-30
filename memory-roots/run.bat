@echo off
cd /d "%~dp0"
where go >nul 2>&1 || (echo Install Go 1.22 or newer first. & pause & exit /b 1)
go build -o memoryroots.exe .
if errorlevel 1 (pause & exit /b 1)
memoryroots.exe %*
