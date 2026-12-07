# AGENTS.md

Afspraken voor iedereen die aan Boswacht werkt: Lukas, Elias, Claude en ChatGPT.

## Project

Boswacht simuleert een zwerm kleine drones (DJI Mini-klasse, < 250 g) in de browser, met failsafes die zo dicht mogelijk bij echte hardware liggen. Een Go-backend koppelt laptops aan elkaar en praat met een echte Tello EDU.

- `index.html` + `src/demo.mjs` + `src/world.mjs`: de lichte 2D-vluchtleidingskaart (canvas). Werkt los of gedeeld via de backend (`/api/room`, `/api/events`, `/api/action`).
- `3d.html` + `src/main.ts`: de 3D-voxelwereld in Babylon.js met 1000 drones en volledige fysica.
- `src/sim/`: simulatiekern in TypeScript, zonder browser-API's. Hier zitten fysica, weer, batterij, verbinding en failsafes.
- `src/render/`, `src/ui/`, `src/game/`, `src/input/`, `src/net/`: alles wat de browser nodig heeft.
- `src/flight-safety.mjs`: de conservatieve veiligheidspoort voor de eerste echte vlucht ("bij twijfel landen"). De Go-versie in `backend/safety/` moet dezelfde tests halen.
- `backend/`: Go (enkel standaardbibliotheek). Relay tussen laptops en de Tello-brug.

## Commando's

```bash
npm install
npm test          # alle tests van de simulatie
npm run dev       # http://localhost:5173
npm run build     # typecheck + productiebuild

cd backend
go test ./...
go run . -sim     # relay + Tello-brug tegen een nep-Tello
```

## Regels

- **Veiligheid gaat voor.** Een wijziging aan een failsafe of de kill switch komt er enkel met een test erbij.
- Een failsafe mag een drone enkel naar een strengere toestand sturen (stilhangen < terugkeren < landen < motoren uit), nooit terug.
- Geen wapens of militaire toepassingen. "Schieten" betekent hier foto's schieten.
- Schrijf code-opmerkingen, commits en documentatie in het Nederlands. Namen in de code mogen Engels zijn.
- Draai `npm test` en `go test ./...` voor je pusht. Push klein en vaak, zodat de anderen kunnen meekijken.
- Echte cijfers (massa, wind, batterij) staan in `src/sim/specs.ts`, met bronnen in `docs/veiligheid.md`. Verzin geen nieuwe zonder bron.
