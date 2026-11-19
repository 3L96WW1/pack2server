param(
    [string]$Output = "dist\Pack2Server.exe"
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

Write-Host "==> go test ./..." -ForegroundColor Cyan
go test ./...

Write-Host "==> building Windows GUI" -ForegroundColor Cyan
if (Get-Command goversioninfo -ErrorAction SilentlyContinue) {
    goversioninfo -64 -icon cmd\pack2server\app.ico -manifest cmd\pack2server\app.manifest -o cmd\pack2server\rsrc_windows_amd64.syso cmd\pack2server\versioninfo.json
}
$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOARCH = "amd64"
New-Item -ItemType Directory -Force -Path (Split-Path -Parent $Output) | Out-Null
go build -trimpath -ldflags "-s -w -H windowsgui" -o $Output ./cmd/pack2server

Write-Host "Built: $Output" -ForegroundColor Green
Write-Host "Resource file: cmd\pack2server\rsrc_windows_amd64.syso" -ForegroundColor DarkGray
