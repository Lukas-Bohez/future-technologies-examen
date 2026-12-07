# Getij · dronezwerm boven een voxelzee

Getij is een reddingssimulatie in Babylon.js. Vlieg met je oranje drone boven de golven en verder over het strand, het bos en de vuurtoren. Fotografeer mensen in nood om het reddingsteam te verwittigen. Elke ronde brengt nieuwe meldingen op andere plekken. De hoogtebeveiliging houdt rekening met golven, terrein, obstakels en mensen.

**[Speel Getij](https://lukas-bohez.github.io/future-technologies-examen/)** · [Pitch van drie minuten](docs/pitch.md) · [Video van de eerste kustdemo](docs/getij-demo.webm)

[Crazyflie 2.1 (hackathondrone)](docs/crazyflie.md) · [DJI-compatibiliteit en Go-tafelproef](docs/hardware.md) · [Testverslag](docs/testverslag.md) · [AI-verantwoording](docs/ai-verantwoording.md)


## Downloaden en starten

Download de nieuwste versie bij [Releases](https://github.com/Lukas-Bohez/future-technologies-examen/releases/latest): **Getij-…-windows-amd64.exe** voor Windows, of het bestand voor Linux of macOS. Dubbelklik: Getij start op http://127.0.0.1:4175/ en opent je browser. Sluit het venster om te stoppen. Voor de 3D-wereld haalt de browser Babylon.js op via internet.

Windows kan waarschuwen omdat het programma niet ondertekend is: kies **Meer info → Toch uitvoeren**. Op macOS: rechtsklik → **Open**. Voor multiplayer in de klas start je `Getij-…exe -listen 0.0.0.0:4175` en opent iedereen het LAN-adres van die laptop.

## Bediening

Start de vlucht. Met **Z/S** kantel je de neus en vlieg je voor- of achteruit. Met **Q/D** vlieg je zijwaarts. **E/A** regelt de hoogte. **↑/↓** stuurt de pitch met kleinere uitslag en **←/→** draait de neus. Richtingen volgen de neus van de drone. Bij loslaten vlakt de drone af en remt geleidelijk. Op een touchscreen kun je de knoppen vasthouden. Bij weinig vrije hoogte knipperen het lampje en de melding. De hoogtebeveiliging rekent met 1,2 spelmeter vrije ruimte onder de romp. Spatie bevriest de oefening. Alleen **Nieuwe oefening** heft de noodstop op.

Kies **QWERTY** bij Toetsenbord voor **W/S** vooruit en achteruit, **A/D** zijwaarts en **E/Q** stijgen en dalen. Wissel met **C** tussen volgcamera en cockpitcamera. Met **Kaartoverzicht** zie je het hele gebied. Zoek de rode bakens, breng iemand in het cockpitbeeld en druk op **F** zodra het vizier oplicht. Ook vanuit de volgcamera neemt **F** een cockpitfoto. De foto blijft in je browser. In multiplayer delen spelers de reddingsteller en krijgen ze tegelijk nieuwe oproepen.

De autonome drones verkennen verschillende delen van de kust. Civiele drones wijken al uit voor de verwachte vliegroute van een reddingsdrone. De reddingsdrone houdt een noodsignaal in beeld. Strandbezoekers wandelen, spelen met een ballon of kijken naar zee. Bij een incident maken ze ruimte en bij regen trekken ze richting de duinen. Onder **Wat doen de drones en strandbezoekers?** zie je hun actuele beslissingen. Via **Civiele drones** kies je zes of twaalf toestellen, of een belastingproef met 1.000 toestellen.

De hoogtewaarschuwing kijkt tot 1,5 seconde vooruit. Ze projecteert de huidige snelheid en berekent de golf- en terreinhoogte onder het voorspelde pad. De waarschuwing toont de geschatte tijd tot de dalingsgrens. Bij het bereiken van de grens houdt de simulator de drone op veilige hoogte.

De kaart loopt visueel door achter het vlieggebied. De zendboei bepaalt de onzichtbare vlieggrens. Je ziet het resterende bereik in de HUD, en de besturing remt bij de grens. Spelers houden onderling afstand. Civiele drones kiezen zelf een uitwijkrichting bij naderend verkeer.

Volg vanaf het strand de vijf ringen tussen de bomen, onder de kruinen en door de grot. Vlieg door het midden van de gele ring. Als je ongeveer op koers zit, helpt de drone met richting en hoogte. Voor een stam, wand of plafond remt de vlieghulp. Na vijf geldige passages verschijnen nieuwe ringen op andere plekken. Iedere piloot heeft een eigen parcoursstand.

Met **Start fleszoektocht** stuur je tijdens de vlucht een verkenner langs de kust. Zoek ondertussen zelf naar de groene fles. Zodra de verkenner de fles spot, meldt hij een sector. Richt je drone van dichtbij op de fles en druk op **F**. In multiplayer delen de spelers dezelfde zoekopdracht. Na een geslaagde foto kun je opnieuw zoeken op een andere plek.

## Lokaal met Go

Met Go 1.22 of hoger start je vanaf de projectmap met **go run .**. Open [Getij](http://127.0.0.1:4175/) in je browser. De zee gebruikt WebGL en haalt Babylon.js 8.0.0 op via jsDelivr.

Op GitHub Pages speel je solo. Voor automatisch LAN-multiplayer start elke speler **go run .** op de eigen laptop en opent Getij lokaal. De servers vinden elkaar via multicast op hetzelfde lokale netwerk; de oudste bereikbare server beheert de gedeelde zee en de andere servers sturen `/api/sea`-verkeer daarnaartoe. Bij de eerste netwerktoegang kan Windows om toestemming voor privé-netwerken vragen. Sta dat toe. Gastnetwerken met client isolation of netwerken die multicast blokkeren, kunnen automatische ontdekking verhinderen. Dan kan iedereen rechtstreeks het LAN-adres van de host openen, bijvoorbeeld **http://192.168.1.10:4175/**. Als de host wegvalt, verloopt de ontdekking na enkele seconden en wordt de lokale zee solo.

Getij toont **LAN** of **Solo** naast het aantal piloten. De gedeelde zee ondersteunt maximaal acht piloten. De LAN-proxy stuurt alleen `/api/sea` door: de hardwarepiloot blijft loopback-only en de DJI-brug blijft token-beveiligd. Een centrale server is nog niet ingericht; centrale multiplayer volgt later.

## Testen

Tijdens een zeevlucht kun je via **Activeer storing** een windstoot, regenbui, lage batterij of verlies van telemetrie simuleren. Wind en regen veranderen de golven voor alle spelers. Piloten en autonome drones keren terug en nieuw vertrek is geblokkeerd. De windstoot trekt na 18 simulatieseconden weg. Regen blijft tot een nieuwe oefening. Een lage batterij roept alleen jouw drone terug. Bij verlies van telemetrie blijft de uitkomst onbekend.

**npm test** controleert onder meer de vlieglogica, de kust en de routes voor 1.000 civiele drones. **go test -timeout 40s ./...** controleert de gedeelde missie, onafhankelijke piloten en de noodstop. Na een wijziging in `src/coast.mjs` werk je het gedeelde hoogteprofiel bij met **npm run coast:data**.

De zee gebruikt een vereenvoudigd hoogtemodel en regelgestuurde zwermbewegingen. De grens is een spelparameter. Een fysieke drone heeft meetruis, vertraging en een begrensde stijgsnelheid.
