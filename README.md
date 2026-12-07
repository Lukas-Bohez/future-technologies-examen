# Getij · dronezwerm boven een voxelzee

Getij is een reddingssimulatie in Babylon.js. Vlieg met je oranje drone boven de golven en verder over het strand, het bos en de vuurtoren. Fotografeer mensen in nood om het reddingsteam te verwittigen. Elke ronde brengt nieuwe meldingen op andere plekken. De hoogtebeveiliging houdt rekening met golven, terrein, obstakels en mensen.

**[Speel Getij](https://lukas-bohez.github.io/future-technologies-examen/)** · [Pitch van drie minuten](docs/pitch.md) · [Video van de eerste kustdemo](docs/getij-demo.webm)

[DJI-compatibiliteit en Go-tafelproef](docs/hardware.md) · [Testverslag](docs/testverslag.md) · [AI-verantwoording](docs/ai-verantwoording.md)

## Bediening

Start de vlucht. Met **Z/S** kantel je de neus en vlieg je voor- of achteruit. Met **Q/D** vlieg je zijwaarts. **E/A** regelt de hoogte. **↑/↓** stuurt de pitch met kleinere uitslag en **←/→** draait de neus. Richtingen volgen de neus van de drone. Bij loslaten vlakt de drone af en remt geleidelijk. Op een touchscreen kun je de knoppen vasthouden. Bij weinig vrije hoogte knipperen het lampje en de melding. De hoogtebeveiliging rekent met 1,2 spelmeter vrije ruimte onder de romp. Spatie bevriest de oefening. Alleen **Nieuwe oefening** heft de noodstop op.

Kies **QWERTY** bij Toetsenbord voor **W/S** vooruit en achteruit, **A/D** zijwaarts en **E/Q** stijgen en dalen. Wissel met **C** tussen volgcamera en cockpitcamera. Met **Kaartoverzicht** zie je het hele gebied. Zoek de rode bakens, richt je neus op iemand en druk op **F** zodra het vizier oplicht. Blijf 3 tot 14 spelmeter boven de persoon. De laatste foto blijft in je browser. In multiplayer delen spelers de reddingsteller en krijgen ze tegelijk nieuwe oproepen.

De 1.000 civiele drones hebben eigen filmroutes, hangen tussendoor stil en wijken in hoogte uit voor naderende spelers. Strandbezoekers bewegen langs de kust. De reddingsgevallen worden apart gesimuleerd en verschijnen geleidelijk, waaronder een zwemmer in nood en een bezoeker die onder het zand zit.

De hoogtewaarschuwing kijkt tot 1,5 seconde vooruit. Ze projecteert de huidige snelheid en berekent de golf- en terreinhoogte onder het voorspelde pad. De waarschuwing toont de geschatte tijd tot de dalingsgrens. Bij het bereiken van de grens houdt de simulator de drone op veilige hoogte.

Volg vanaf het strand de vijf ringen het bos in. Vlieg door het midden van de gele ring. Als je ongeveer op koers zit, helpt de drone met de richting en hoogte. Voor een boom remt hij en klimt hij. De teller gaat pas omhoog als de drone echt door de ring vliegt. Elke speler heeft een eigen parcoursstand.

## Lokaal met Go

Met Go 1.22 of hoger start je vanaf de projectmap met **go run .**. Open [Getij](http://127.0.0.1:4175/) in je browser. De zee gebruikt WebGL en haalt Babylon.js 8.0.0 op via jsDelivr.

Op GitHub Pages speel je solo. Voor multiplayer op hetzelfde netwerk start je op één laptop **go run . -listen 0.0.0.0:4175**. Open op elke laptop het LAN-adres van de host, bijvoorbeeld **http://192.168.1.10:4175/**. Elke speler klikt op **Start vlucht** en bestuurt een eigen oranje drone. Andere spelers zie je in blauw. De missie ondersteunt acht piloten. Iedereen kan een gezamenlijke noodstop geven. Bij verlies van stuurgegevens keert de drone van die speler na twee seconden terug naar zijn eigen dek.

## Testen

Tijdens een zeevlucht kun je via **Activeer storing** een windstoot, regenbui, lage batterij of verlies van telemetrie simuleren. De eerste drie breken de vlucht af en sturen de oranje drone terug naar het drijvende dek. Bij verlies van telemetrie verdwijnt de drone uit beeld en blijft de uitkomst onbekend.

**npm test** controleert onder meer de vlieglogica, de kust en de routes voor 1.000 civiele drones. **go test -timeout 40s ./...** controleert de gedeelde missie, onafhankelijke piloten en de noodstop. Na een wijziging in `src/coast.mjs` werk je het gedeelde hoogteprofiel bij met **npm run coast:data**.

De zee gebruikt een vereenvoudigd hoogtemodel en regelgestuurde zwermbewegingen. De grens is een spelparameter. Een fysieke drone heeft meetruis, vertraging en een begrensde stijgsnelheid.
