# Getij · dronezwerm boven een voxelzee

Getij is een Babylon.js-vliegsimulator voor bezoekers van een roboticalabo. Bestuur de oranje drone, daal bewust te laag en kijk hoe de hoogtebeveiliging ingrijpt. Kies 64, 256 of 1.000 toestellen inclusief je eigen drone.

**[Speel de zee-demo](https://lukas-bohez.github.io/future-technologies-examen/)** · [Boswacht-kaart](https://lukas-bohez.github.io/future-technologies-examen/bos.html) · [Pitch van drie minuten](docs/pitch.md)

[DJI-compatibiliteit en Go-tafelproef](docs/hardware.md) · [Testverslag](docs/testverslag.md) · [AI-verantwoording](docs/ai-verantwoording.md)

## Bediening

Start de vlucht. Met **Z/S** kantel je de neus en vlieg je voor- of achteruit. Met **Q/D** vlieg je zijwaarts. **E/A** regelt de hoogte. **↑/↓** stuurt de pitch met kleinere uitslag en **←/→** draait de neus. Richtingen volgen de neus van de drone. Bij loslaten vlakt de drone af en remt geleidelijk. Op een touchscreen kun je de knoppen vasthouden. Bij weinig vrije hoogte knipperen het lampje en de melding. De hoogtebeveiliging rekent met 1,2 spelmeter vrije ruimte onder de romp. Spatie bevriest de oefening. Alleen **Nieuwe oefening** heft de noodstop op.

## Lokaal met Go

Met Go 1.22 of hoger start je vanaf de projectmap met **go run .**. Open [Getij](http://127.0.0.1:4175/) in je browser. De zee gebruikt WebGL en haalt Babylon.js 8.0.0 op via jsDelivr.

Voor de gedeelde zee start je op één laptop **go run . -listen 0.0.0.0:4175**. Gebruik een vertrouwd klasnetwerk waarop de host bereikbaar is. Open op beide laptops hetzelfde adres, bijvoorbeeld **http://192.168.1.10:4175/ocean.html** met het LAN-IP van je host. Wie als eerste de vlucht start, bestuurt de oranje drone. Beide schermen tekenen de zwerm met dezelfde golfklok. Iedereen kan de noodstop bedienen. Na twee seconden zonder stuurbericht neemt de simulator over en landt de drone op het dek, ook als niemand meer meekijkt. Kies Nieuwe oefening om opnieuw te beginnen.

Op http://localhost:4175/ staat de aparte vluchtleidingskaart met storingen en zoekwedstrijd. De Go-server verdeelt de toestand van die kaart via Server-Sent Events. Op GitHub Pages draait elke browser zelfstandig.

## Testen

Tijdens een zeevlucht kun je via **Activeer storing** een windstoot, regenbui, lage batterij of verlies van telemetrie simuleren. De eerste drie breken de vlucht af en sturen de oranje drone terug naar het drijvende dek. Bij verlies van telemetrie verdwijnt de drone uit beeld en blijft de uitkomst onbekend.

**npm test** controleert de vlieglogica, waaronder 2.400 stappen dalen boven bewegende golven. **go test -timeout 30s ./...** controleert onder meer twee gelijktijdige clients en de noodstop van een vloot met 1.000 toestellen.

De zee gebruikt een vereenvoudigd hoogtemodel en regelgestuurde zwermbewegingen. De grens is een spelparameter. Een fysieke drone heeft meetruis, vertraging en een begrensde stijgsnelheid.
