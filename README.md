# Getij · dronezwerm boven een voxelzee

Getij is een reddingssimulatie in Babylon.js. Vlieg met je oranje drone boven de golven, volg de kust tot aan de vuurtoren en fotografeer drie personen om het reddingsteam te verwittigen. De hoogtebeveiliging volgt de zee en het land.

**[Speel Getij](https://lukas-bohez.github.io/future-technologies-examen/)** · [Pitch van drie minuten](docs/pitch.md)

[DJI-compatibiliteit en Go-tafelproef](docs/hardware.md) · [Testverslag](docs/testverslag.md) · [AI-verantwoording](docs/ai-verantwoording.md)

## Bediening

Start de vlucht. Met **Z/S** kantel je de neus en vlieg je voor- of achteruit. Met **Q/D** vlieg je zijwaarts. **E/A** regelt de hoogte. **↑/↓** stuurt de pitch met kleinere uitslag en **←/→** draait de neus. Richtingen volgen de neus van de drone. Bij loslaten vlakt de drone af en remt geleidelijk. Op een touchscreen kun je de knoppen vasthouden. Bij weinig vrije hoogte knipperen het lampje en de melding. De hoogtebeveiliging rekent met 1,2 spelmeter vrije ruimte onder de romp. Spatie bevriest de oefening. Alleen **Nieuwe oefening** heft de noodstop op.

De camera volgt je drone van achteren. Wissel met **C** tussen volgcamera en cockpitcamera. Met **Kaartoverzicht** zie je het hele gebied. Vlieg naar de boei, het strand en de bosrand. Richt je neus op een persoon tot het vizier oplicht en druk op **F** of **Maak foto**. De laatste foto blijft in je browser. In multiplayer delen de spelers de voortgang van de missie.

De hoogtewaarschuwing kijkt tot 1,5 seconde vooruit. Ze projecteert de huidige snelheid en berekent de golf- en terreinhoogte onder het voorspelde pad. De waarschuwing toont de geschatte tijd tot de dalingsgrens. Bij het bereiken van de grens houdt de simulator de drone op veilige hoogte.

## Lokaal met Go

Met Go 1.22 of hoger start je vanaf de projectmap met **go run .**. Open [Getij](http://127.0.0.1:4175/) in je browser. De zee gebruikt WebGL en haalt Babylon.js 8.0.0 op via jsDelivr.

Op GitHub Pages speel je solo. Voor multiplayer op hetzelfde netwerk start je op één laptop **go run . -listen 0.0.0.0:4175**. Open op elke laptop het LAN-adres van de host, bijvoorbeeld **http://192.168.1.10:4175/**. Elke speler klikt op **Start vlucht** en bestuurt een eigen oranje drone. Andere spelers zie je in blauw. De missie ondersteunt acht piloten. Iedereen kan een gezamenlijke noodstop geven. Bij verlies van stuurgegevens keert de drone van die speler na twee seconden terug naar zijn eigen dek.

## Testen

Tijdens een zeevlucht kun je via **Activeer storing** een windstoot, regenbui, lage batterij of verlies van telemetrie simuleren. De eerste drie breken de vlucht af en sturen de oranje drone terug naar het drijvende dek. Bij verlies van telemetrie verdwijnt de drone uit beeld en blijft de uitkomst onbekend.

**npm test** controleert de vlieglogica, waaronder 2.400 stappen dalen boven bewegende golven. **go test -timeout 30s ./...** controleert onder meer twee gelijktijdige clients en de noodstop van een vloot met 1.000 toestellen.

De zee gebruikt een vereenvoudigd hoogtemodel en regelgestuurde zwermbewegingen. De grens is een spelparameter. Een fysieke drone heeft meetruis, vertraging en een begrensde stijgsnelheid.
