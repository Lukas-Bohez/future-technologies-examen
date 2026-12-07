# AI-verantwoording

Dit project is bewust gebouwd met twee AI-assistenten naast elkaar. Het concept vroeg om samen met Claude te bouwen, en Claude werkte op zijn beurt samen met ChatGPT in dezelfde repo. Lukas en Elias bepaalden het concept en de taakverdeling, en ze controleerden het resultaat.

## Tools en taakverdeling

| Wie | Tool | Deel van het project |
|---|---|---|
| Lukas Bohez | ChatGPT (OpenAI) | **De Babylon.js-website:**<br>• de voxelzee (`ocean.html`, `src/sea*.mjs`);<br>• de vluchtleidingskaart;<br>• de gedeelde zee via Go;<br>• de Hardwaretafel;<br>• de pitch. |
| Elias Dequidt (deel uitgevoerd met Claude) | Claude Code (Anthropic, model Claude Opus) | **Drone-hardware en DJI-compatibiliteit:**<br>• de veiligheidspoort in Go (`internal/safety`);<br>• de Tello EDU-piloot (`internal/tello`);<br>• de DJI-brug en de referentie-app (`internal/bridge`, `internal/djiapp`);<br>• de zwermkern met 1.000 drones (`src/sim`). |

Beide assistenten pushten naar dezelfde branch (`dev`) en lazen elkaars werk:

- ChatGPT maakte de Tello-piloot van Claude strenger, met minder kans op gelijktijdige fouten.
- ChatGPT hield de simulatienoodstop los van de echte drone.
- Claude paste zijn DJI-brug daarop aan.

`AGENTS.md` beschrijft de afspraken voor iedereen die meewerkt, mens of AI.

## Belangrijkste opdrachten

1. **Het concept** (in het Nederlands, ingekort):
   - een zwerm drones van ±€250, handgroot, uit de DJI-klasse, in Babylon.js en in voxelstijl;
   - zo dicht mogelijk bij echte hardware: wind, regen, storm, een drone die verdwijnt, een lege batterij en verbindingsverlies, telkens met een veilige landing;
   - een werkende noodstop voor de eerste vlucht;
   - niets militairs.
2. "En backend is Go."
3. "Push frequent zodat Elias alles ziet en kan meewerken."
4. **Concept 1:**
   - een zee met golven;
   - drones die te laag bij de golven komen, geven een waarschuwing die echt flikkert, en mogen nooit te laag;
   - de speler bestuurt één drone in een zwerm van AI-drones.
5. **De taakverdeling:** Lukas werkt aan de Babylon-website, Claude aan de drone-hardware en de DJI-compatibiliteit.

## Hoe we het AI-werk controleerden

- **Elke veiligheidsregel heeft een test.** Het gaat om de noodstop, verbindingsverlies, de batterij, de golfgrens en de deadlines van DJI-commando's.
  - `npm test` draait de JavaScript-tests.
  - `go test ./...` draait de Go-tests.
  - Een wijziging aan een failsafe komt er enkel met een test erbij.
- **Hardware zonder toestel testen we met nepversies.** Er is een nep-Tello over UDP en een gesimuleerde DJI-telefoon over HTTP. Een echte vlucht staat nog open; zie [testverslag.md](testverslag.md).
- **Cijfers moeten een bron hebben.** Massa, wind, batterij en wetgeving komen uit fabrieksspecificaties of officiële bronnen, die bij de code of in [hardware.md](hardware.md) staan.
- **De AI mag niets beweren wat niet getest is.** Waar iets onzeker is, staat dat erbij. Zo staan de MSDK-keynamen voor de Android-app in [dji-bridge.md](dji-bridge.md) als "te verifiëren".

## Grenzen

- De simulatie is vereenvoudigd. Een echte drone heeft meetruis, vertraging en firmware die niet alles toelaat, zoals een motorstop in de lucht bij DJI.
- De Android-app voor DJI is nog niet gebouwd. Er is enkel een geteste referentie in Go.
