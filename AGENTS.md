# AGENTS.md

Afspraken voor Lukas, Elias, Claude en ChatGPT bij het examenproject Getij.

## Project

Getij is één voxelwereld: zee, strand, bos en vuurtoren, met mensen om te redden door ze te fotograferen. Lukas werkt aan de Babylon-interface. Elias werkt aan hardware en DJI-compatibiliteit. Zet gedeelde updates op `dev`.

- `ocean.html` en `src/sea.mjs` vormen de Babylon-demo. `src/sea-physics.mjs` berekent de golven en hoogtebeveiliging voor de solo-oefening.
- `src/coast.mjs` is de kust van dezelfde wereld (noordkant, z ≥ 38): strand, duinen, bos, vuurtoren, de mensen en de fotoredding. Eén thin-instance-mesh voor alle vaste voxels. `sea-physics.mjs` gebruikt `landUnderDrone` en `personFloor` als extra vloer. `coast.go` is dezelfde kust voor de gedeelde zee; `testdata/coast-fixture.json` (uit `src/coast-fixture.mjs`) houdt JS en Go gelijk.
- `main.go` serveert de pagina's. `sea_room.go` bewaart de gedeelde zeevlucht voor piloot en meekijkers.
- `tools/record-demo.mjs` neemt `docs/getij-demo.webm` opnieuw op met headless Chrome (geen ffmpeg nodig).
- `index.html` en het oude `bos.html` sturen door naar `ocean.html`. De aparte 2D-kaart is weg: het bos ligt nu aan de kust. De Go-routes `/api/room` en `/api/events` van die kaart bestaan nog en kunnen weg.
- `internal/telemetry/`, `drone_status.go` en `cmd/dronebench/` lezen meetgegevens voor de hardwareproef. [API en compatibiliteit](docs/hardware.md)
- **Echte toestellen besturen:**
  - `internal/safety/` is de Go-versie van `src/flight-safety.mjs`, met dezelfde testgevallen.
  - `internal/tello/` is de piloot voor de Tello EDU, met een nep-Tello voor tests. Opstijgen kan enkel met `-tello-arm` en na een bevestigde noodstoptest.
  - `hardware_pilot.go` en `hardware_bench.go` zetten die piloot op `/api/hardware/pilot`, enkel bereikbaar vanaf de servercomputer.
- **DJI Mini via een Android-app met MSDK V5:**
  - `internal/bridge/` en `dji_bridge.go` zijn de brug naar de app.
  - `internal/djiapp/` en `cmd/djiapp/` zijn een geteste referentie-app met een gesimuleerde Mini. [Protocol](docs/dji-bridge.md)
- `src/sim/` is een TypeScript-zwermkern met 1.000 drones: fysica, weer, golven en failsafes, zonder browser-API's. De website gebruikt die kern nog niet; `npm test` test hem wel.

## Commando's

```bash
npm test
go test -timeout 30s ./...
go run .
```

## Regels

- **Veiligheid gaat voor.** Een wijziging aan een failsafe of de kill switch komt er enkel met een test erbij.
- Een failsafe mag een drone enkel naar een strengere toestand sturen (stilhangen < terugkeren < landen < motoren uit), nooit terug.
- Geen wapens of militaire toepassingen. "Schieten" betekent hier foto's schieten.
- Schrijf code-opmerkingen, commits en documentatie in het Nederlands. Namen in de code mogen Engels zijn.
- Draai `npm test` en `go test ./...` voor je pusht. Push klein en vaak, zodat de anderen kunnen meekijken.
- Benoem simulatiegrenzen als spelwaarden. Link bij eigenschappen van echte toestellen en zenders naar de documentatie van de fabrikant.
