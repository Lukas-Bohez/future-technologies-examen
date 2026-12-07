# Start heel Getij in één keer: stopt oude versies, bouwt de server en de
# golfwacht-brug opnieuw, en start ze elk in een eigen venster (met hun log).
# De server opent het spel zelf in de browser.
#
#   .\start.cmd                 server + brug voor de module via Wi-Fi (:4210)
#   .\start.cmd -Pull           eerst de nieuwste versie van dev ophalen
#   .\start.cmd -Usb            module via de USB-kabel in plaats van Wi-Fi
#   .\start.cmd -GeenModule     enkel het spel, zonder brug
#   .\start.cmd -Stop           alles stoppen
param(
  [switch]$Pull,
  [switch]$Usb,
  [switch]$GeenModule,
  [switch]$Stop,
  [string]$Wifi = ':4210'
)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

function Stop-Getij {
  # De server heet getij-server.exe; een oude 'go run .' heet boswacht.exe.
  $oud = @(Get-Process getij-server, boswacht, golfwacht-brug -ErrorAction SilentlyContinue)
  foreach ($p in $oud) { Write-Host "stop oude $($p.ProcessName) ($($p.Id))"; Stop-Process -Id $p.Id -Force }
  # Wacht tot de poort en de .exe-bestanden vrij zijn.
  foreach ($i in 1..20) {
    if (-not (Get-NetTCPConnection -LocalPort 4175 -State Listen -ErrorAction SilentlyContinue)) { break }
    Start-Sleep -Milliseconds 250
  }
  if (Get-NetTCPConnection -LocalPort 4175 -State Listen -ErrorAction SilentlyContinue) {
    throw 'Poort 4175 blijft bezet door een ander programma. Sluit dat en probeer opnieuw.'
  }
}

Stop-Getij
if ($Stop) { Write-Host 'Getij is gestopt.'; return }

if ($Pull) {
  Write-Host 'nieuwste versie ophalen...'
  git pull --rebase origin dev
  if ($LASTEXITCODE -ne 0) { throw 'git pull lukte niet: los dat eerst op (git status).' }
}

Write-Host 'server bouwen...'
go build -o getij-server.exe .
if ($LASTEXITCODE -ne 0) { throw 'de server bouwt niet' }
if (-not $GeenModule) {
  Write-Host 'brug bouwen...'
  Push-Location hardware
  go build -o golfwacht-brug.exe ./brug
  $ok = $LASTEXITCODE -eq 0
  Pop-Location
  if (-not $ok) { throw 'de brug bouwt niet' }
}

Write-Host 'server starten...'
Start-Process -FilePath (Join-Path $root 'getij-server.exe') -WorkingDirectory $root
$klaar = $false
foreach ($i in 1..40) {
  try { Invoke-RestMethod -TimeoutSec 1 'http://127.0.0.1:4175/api/sea' | Out-Null; $klaar = $true; break } catch { Start-Sleep -Milliseconds 250 }
}
if (-not $klaar) { throw 'de server antwoordt niet: kijk in zijn venster wat er mis is' }

if (-not $GeenModule) {
  $brug = @{ FilePath = (Join-Path $root 'hardware\golfwacht-brug.exe'); WorkingDirectory = (Join-Path $root 'hardware') }
  if ($Usb) {
    Write-Host 'brug starten via USB...'
  } else {
    Write-Host "brug starten via Wi-Fi op $Wifi..."
    $brug.ArgumentList = @('-wifi', $Wifi)
  }
  Start-Process @brug
}
Write-Host 'Getij draait. Sluit de vensters of gebruik .\start.cmd -Stop om te stoppen.'
