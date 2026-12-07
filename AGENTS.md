# AGENTS.md

Afspraken voor Lukas, Elias, Claude en ChatGPT bij het examenproject Getij.

## Project

Getij simuleert een dronezwerm boven een voxelzee. Lukas werkt aan de Babylon-interface. Elias werkt aan hardware en DJI-compatibiliteit. Zet gedeelde updates op `dev`.

- `ocean.html` en `src/sea.mjs` vormen de Babylon-demo. `src/sea-physics.mjs` berekent de golven en hoogtebeveiliging voor de solo-oefening.
- `main.go` serveert de pagina's. `sea_room.go` beheert de gedeelde reddingsmissie en de toestellen van de spelers.
- `index.html` en de oude link `bos.html` openen dezelfde 3D-reddingsmissie.
- `src/coast.mjs` bepaalt het kustprofiel en de reddingslocaties. `npm run coast:data` schrijft het profiel uit voor Go. `src/civilians.mjs` stuurt de civiele drones en bezoekers in de browser.
- `internal/telemetry/`, `drone_status.go` en `cmd/dronebench/` lezen meetgegevens voor de hardwareproef. [API en compatibiliteit](docs/hardware.md)
- **Echte toestellen besturen:**
  - `internal/safety/` is de Go-versie van `src/flight-safety.mjs`, met dezelfde testgevallen.
  - `internal/tello/` is de piloot voor de Tello EDU, met een nep-Tello voor tests. Opstijgen kan enkel met `-tello-arm` en na een bevestigde noodstoptest.
  - `hardware_pilot.go` en `hardware_bench.go` zetten die piloot op `/api/hardware/pilot`, enkel bereikbaar vanaf de servercomputer.
- **DJI Mini via een Android-app met MSDK V5:**
  - `internal/bridge/` en `dji_bridge.go` zijn de brug naar de app.
  - `internal/djiapp/` en `cmd/djiapp/` zijn een geteste referentie-app met een gesimuleerde Mini. [Protocol](docs/dji-bridge.md)
- **Crazyflie 2.1 (de hackathondrone):** `tools/crazyflie/bridge.py` gebruikt dezelfde app-brug met cflib en de Crazyradio. Test: `python -m unittest discover tools/crazyflie`. [Opstelling](docs/crazyflie.md)
- `src/sim/` is een TypeScript-zwermkern met 1.000 drones: fysica, weer, golven en failsafes, zonder browser-API's. De website gebruikt die kern nog niet; `npm test` test hem wel.
- `tools/record-demo.mjs` neemt `docs/getij-demo.webm` opnieuw op met headless Chrome (geen ffmpeg nodig).
- `hardware/`: aparte Go-module voor de golfwacht (ESP32 + MPU6050 + RGB-led + buzzer + knop, optioneel een ultrasone afstandssensor HC-SR04 voor de echte afstand tot het water). `golfwacht/` bevat de logica en is testbaar zonder hardware, `firmware/` is TinyGo, `brug/` koppelt `/api/sea` aan de seriële poort of, met `-wifi`, aan de Arduino-firmware in `golfwacht-wifi/`. Zie `hardware/README.md`.

## Commando's

```bash
npm test
go test -timeout 30s ./...
python -m unittest discover tools/crazyflie
go run .
.\start.cmd       # Windows: stopt oude versies, bouwt en start server + golfwacht-brug (-Pull, -Usb, -GeenModule, -Stop)

cd hardware        # aparte Go-module, valt niet onder go test ./... in de root
go test ./...      # golfwacht-logica en brug, zonder hardware
tinygo flash -target ./esp32-golfwacht.json ./firmware   # flasht via esptool
```

GitHub Actions (`.github/workflows/test.yml`) draait al deze tests bij elke push naar `dev`.

## Regels

- **Veiligheid gaat voor.** Een wijziging aan een failsafe of de kill switch komt er enkel met een test erbij.
- Een failsafe mag een drone enkel naar een strengere toestand sturen (stilhangen < terugkeren < landen < motoren uit), nooit terug.
- Geen wapens of militaire toepassingen. "Schieten" betekent hier foto's schieten.
- Schrijf code-opmerkingen, commits en documentatie in het Nederlands. Namen in de code mogen Engels zijn.
- Draai `npm test` en `go test ./...` voor je pusht. Push klein en vaak, zodat de anderen kunnen meekijken.
- Benoem simulatiegrenzen als spelwaarden. Link bij eigenschappen van echte toestellen en zenders naar de documentatie van de fabrikant.
- De grenzen voor vrije hoogte (begrenzer 1,2 m, waarschuwing 1,85 m) staan in `src/zee-grenzen.json`. Browser, server en golfwacht hebben elk een test die controleert dat hun constanten daarmee overeenkomen: pas ze overal samen aan.
