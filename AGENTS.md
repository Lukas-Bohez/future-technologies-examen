# AGENTS.md

Afspraken voor Lukas, Elias, Claude en ChatGPT bij het examenproject Getij.

## Project

Getij simuleert een dronezwerm boven een voxelzee. Lukas werkt aan de Babylon-interface. Elias werkt aan hardware en DJI-compatibiliteit. Zet gedeelde updates op `dev`.

- `ocean.html` en `src/sea.mjs` vormen de Babylon-demo. `src/sea-physics.mjs` berekent de golven en hoogtebeveiliging voor de solo-oefening.
- `main.go` serveert de pagina's. `sea_room.go` bewaart de gedeelde zeevlucht voor piloot en meekijkers.
- `index.html`, `src/demo.mjs` en `src/world.mjs` vormen de 2D-vluchtleidingskaart met zoekwedstrijd.
- `internal/telemetry/`, `drone_status.go` en `cmd/dronebench/` verwerken uitsluitend meetgegevens voor de hardwareproef. [API en compatibiliteit](docs/hardware.md)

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
