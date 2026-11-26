$ErrorActionPreference = "Stop"
$env:PATH = "$env:USERPROFILE\go\bin;$env:PATH"

wails build

$built = Join-Path $PSScriptRoot "build\bin\PawchiveExtractor.exe"
$root = Join-Path $PSScriptRoot "PawchiveExtractor.exe"
if (-not (Test-Path $built)) { throw "Build output not found: $built" }
Copy-Item $built $root -Force
Write-Host "OK -> $root"
