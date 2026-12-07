# Getij · dronezwerm boven een voxelzee

Getij is een reddingssimulatie in Babylon.js. Vlieg met je oranje drone boven de golven en verder over het strand, het bos en de vuurtoren. Fotografeer mensen in nood om het reddingsteam te verwittigen. Elke ronde brengt nieuwe meldingen op andere plekken. De hoogtebeveiliging houdt rekening met golven, terrein, obstakels en mensen.

**[Speel Getij](https://lukas-bohez.github.io/future-technologies-examen/)** · [Pitch van drie minuten](docs/pitch.md) · [Video van de eerste kustdemo](docs/getij-demo.webm)

[Crazyflie 2.1 (hackathondrone)](docs/crazyflie.md) · [DJI-compatibiliteit en Go-tafelproef](docs/hardware.md) · [Testverslag](docs/testverslag.md) · [AI-verantwoording](docs/ai-verantwoording.md)

## Bediening

Start de vlucht. Met **Z/S** kantel je de neus en vlieg je voor- of achteruit. Met **Q/D** vlieg je zijwaarts. **E/A** regelt de hoogte. **↑/↓** stuurt de pitch met kleinere uitslag en **←/→** draait de neus. Richtingen volgen de neus van de drone. Bij loslaten vlakt de drone af en remt geleidelijk. Op een touchscreen kun je de knoppen vasthouden. Bij weinig vrije hoogte knipperen het lampje en de melding. De hoogtebeveiliging rekent met 1,2 spelmeter vrije ruimte onder de romp. Spatie bevriest de oefening. Alleen **Nieuwe oefening** heft de noodstop op.

Kies **QWERTY** bij Toetsenbord voor **W/S** vooruit en achteruit, **A/D** zijwaarts en **E/Q** stijgen en dalen. Wissel met **C** tussen volgcamera en cockpitcamera. Met **Kaartoverzicht** zie je het hele gebied. Zoek de rode bakens, richt je neus op iemand en druk op **F** zodra het vizier oplicht. Blijf 3 tot 14 spelmeter boven de persoon. De laatste foto blijft in je browser. In multiplayer delen spelers de reddingsteller en krijgen ze tegelijk nieuwe oproepen.

Zes civiele drones patrouilleren, reageren op naderende piloten, houden mensen in nood in beeld en keren bij een lage batterij terug om te laden. Onder **Wat doen de autonome drones?** zie je hun actuele beslissingen. Twaalf strandbezoekers lopen om andere mensen heen en maken ruimte bij incidenten. Via **Civiele drones** kun je ook twaalf drones kiezen of een belastingproef met 1.000 toestellen draaien.

De hoogtewaarschuwing kijkt tot 1,5 seconde vooruit. Ze projecteert de huidige snelheid en berekent de golf- en terreinhoogte onder het voorspelde pad. De waarschuwing toont de geschatte tijd tot de dalingsgrens. Bij het bereiken van de grens houdt de simulator de drone op veilige hoogte.

De kaart loopt visueel door achter het vlieggebied. De zendboei bepaalt de onzichtbare vlieggrens. Je ziet het resterende bereik in de HUD, en de besturing remt bij de grens. Spelers houden onderling afstand. Civiele drones kiezen zelf een uitwijkrichting bij naderend verkeer.

Volg vanaf het strand de vijf ringen tussen de bomen, onder de kruinen en door de grot. Vlieg door het midden van de gele ring. Als je ongeveer op koers zit, helpt de drone met richting en hoogte. Voor een stam, wand of plafond remt de vlieghulp. Na vijf geldige passages verschijnen nieuwe ringen op andere plekken. Iedere piloot heeft een eigen parcoursstand.

Met **Start fleszoektocht** stuur je tijdens de vlucht een verkenner langs de kust. Zoek ondertussen zelf naar de groene fles. Zodra de verkenner de fles spot, meldt hij een sector. Richt je drone van dichtbij op de fles en druk op **F**. In multiplayer delen de spelers dezelfde zoekopdracht. Na een geslaagde foto kun je opnieuw zoeken op een andere plek.

## Lokaal met Go

Met Go 1.22 of hoger start je vanaf de projectmap met **go run .**. Open [Getij](http://127.0.0.1:4175/) in je browser. De zee gebruikt WebGL en haalt Babylon.js 8.0.0 op via jsDelivr.

Op GitHub Pages speel je solo. Voor multiplayer op hetzelfde netwerk start je op één laptop **go run . -listen 0.0.0.0:4175**. Open op elke laptop het LAN-adres van de host, bijvoorbeeld **http://192.168.1.10:4175/**. Elke speler klikt op **Start vlucht** en bestuurt een eigen oranje drone. Andere spelers zie je in blauw. De missie ondersteunt acht piloten. Iedereen kan een gezamenlijke noodstop geven. Bij verlies van stuurgegevens keert de drone van die speler na twee seconden terug naar zijn eigen dek.

## Testen

Tijdens een zeevlucht kun je via **Activeer storing** een windstoot, regenbui, lage batterij of verlies van telemetrie simuleren. De eerste drie breken de vlucht af en sturen de oranje drone terug naar het drijvende dek. Bij verlies van telemetrie verdwijnt de drone uit beeld en blijft de uitkomst onbekend.

**npm test** controleert onder meer de vlieglogica, de kust en de routes voor 1.000 civiele drones. **go test -timeout 40s ./...** controleert de gedeelde missie, onafhankelijke piloten en de noodstop. Na een wijziging in `src/coast.mjs` werk je het gedeelde hoogteprofiel bij met **npm run coast:data**.

De zee gebruikt een vereenvoudigd hoogtemodel en regelgestuurde zwermbewegingen. De grens is een spelparameter. Een fysieke drone heeft meetruis, vertraging en een begrensde stijgsnelheid.
