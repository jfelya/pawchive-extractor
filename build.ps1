$ErrorActionPreference = "Stop"
$env:PATH = "$env:USERPROFILE\go\bin;$env:PATH"

wails build

$built = Join-Path $PSScriptRoot "build\bin\PawchiveExtractor.exe"
$root = Join-Path $PSScriptRoot "PawchiveExtractor.exe"
if (-not (Test-Path $built)) { throw "Build output not found: $built" }
Copy-Item $built $root -Force
Write-Host "OK -> $root"

go build -trimpath -ldflags "-s -w" -o (Join-Path $PSScriptRoot "PawchiveBot.exe") ./cmd/bot
if (-not (Test-Path (Join-Path $PSScriptRoot "PawchiveBot.exe"))) { throw "Bot build failed" }
Write-Host "OK -> PawchiveBot.exe"

go build -trimpath -ldflags "-s -w -H windowsgui" -o (Join-Path $PSScriptRoot "PawchiveBotTray.exe") ./cmd/bot
if (-not (Test-Path (Join-Path $PSScriptRoot "PawchiveBotTray.exe"))) { throw "Tray build failed" }
Write-Host "OK -> PawchiveBotTray.exe"
