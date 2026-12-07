# Getij · dronezwerm boven een voxelzee

Getij is een Babylon.js-vliegsimulator voor bezoekers van een roboticalabo. Bestuur de oranje drone, daal bewust te laag en kijk hoe de hoogtebeveiliging ingrijpt. Kies 64, 256 of 1.000 toestellen inclusief je eigen drone.

**[Speel de zee-demo](https://lukas-bohez.github.io/future-technologies-examen/ocean.html)** · [Pitch van drie minuten](docs/pitch.md)

## Bediening

Start de vlucht. Vlieg met de pijltjes of WASD. Met Q daal je en met E stijg je. Op een touchscreen kun je de knoppen vasthouden. Bij weinig vrije hoogte knipperen het waarschuwingslampje en de melding. De beweging wordt begrensd tot 1,2 spelmeter boven het wateroppervlak onder het middelpunt van je drone. Spatie bevriest de oefening. Alleen **Nieuwe oefening** heft de noodstop op.

## Lokaal met Go

Met Go 1.22 of hoger start je vanaf de projectmap met **go run .**. Open http://localhost:4175/ocean.html. De zee gebruikt WebGL en haalt Babylon.js 8.0.0 op via jsDelivr.

Op http://localhost:4175/ staat de aparte vluchtleidingskaart met storingen en zoekwedstrijd. Voor een klasdemo op een vertrouwd netwerk start je **go run . -listen 0.0.0.0:4175**. Open op beide laptops hetzelfde LAN-adres van de host. De Go-server verdeelt de toestand van de kaart via Server-Sent Events. Op GitHub Pages draait elke browser zelfstandig.

## Testen

**npm test** controleert de vlieglogica, waaronder 2.400 stappen dalen boven bewegende golven. **go test -timeout 30s ./...** controleert onder meer twee gelijktijdige clients en de noodstop van een vloot met 1.000 toestellen.

De zee gebruikt een vereenvoudigd hoogtemodel en regelgestuurde zwermbewegingen. De grens is een spelparameter. Een fysieke drone heeft meetruis, vertraging en een begrensde stijgsnelheid.
