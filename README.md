# Getij · dronezwerm boven een voxelzee

Getij is een reddingssimulatie in Babylon.js. Vlieg met je oranje drone boven de golven en verder over het strand, het bos en de vuurtoren. Fotografeer mensen in nood om het reddingsteam te verwittigen. Na een redding komt er een nieuwe oproep. De hoogtebeveiliging houdt rekening met golven, terrein, obstakels en mensen.

**[Speel Getij](https://lukas-bohez.github.io/future-technologies-examen/)** · [PowerPoint met sprekersnotities](docs/Getij-pitch-definitief.pptx) · [Draaiboek voor de pitch](docs/pitch.md) · [Video van de eerste kustdemo](docs/getij-demo.webm)

[Crazyflie 2.1 (hackathondrone)](docs/crazyflie.md) · [DJI-compatibiliteit en Go-tafelproef](docs/hardware.md) · [Testverslag](docs/testverslag.md) · [AI-verantwoording](docs/ai-verantwoording.md)


## Downloaden en starten

De openbare demo volgt de branch `dev`. Start dezelfde versie lokaal met `go run .` vanuit de projectmap. Op [GitHub Releases](https://github.com/Lukas-Bohez/future-technologies-examen/releases/latest) staan ook kant-en-klare builds voor Windows, Linux en macOS. Die horen bij de versietag die op de release staat.

Windows kan waarschuwen omdat het programma niet ondertekend is: kies **Meer info → Toch uitvoeren**. Op macOS: rechtsklik → **Open**. Voor multiplayer in de klas start je `Getij-…exe -listen 0.0.0.0:4175` en opent iedereen het LAN-adres van die laptop. De Go-server levert ook Babylon.js, zodat de demo over het LAN kan laden zonder internet.

## Bediening

De virtuele vlucht start automatisch. Met **Z/S** kantel je de neus en vlieg je voor- of achteruit. Met **Q/D** vlieg je zijwaarts. **E/A** regelt de hoogte. **↑/↓** stuurt de pitch met kleinere uitslag en **←/→** draait de neus. Houd **Shift** ingedrukt voor een horizontale kruissnelheid van 18 spelmeter per seconde. Richtingen volgen de neus van de drone. Bij loslaten vlakt de drone af en remt geleidelijk. Op een touchscreen kun je de knoppen vasthouden. Bij weinig vrije hoogte knipperen het lampje en de melding. De hoogtebeveiliging rekent met 1,2 spelmeter vrije ruimte onder de romp.

Kies **QWERTY** bij Toetsenbord voor **W/S** vooruit en achteruit, **A/D** zijwaarts en **E/Q** stijgen en dalen. Wissel met **C** tussen volgcamera en cockpitcamera, of zet met **P** het kleine cockpitvenster aan. Zoek de rode bakens, breng iemand binnen 18 spelmeter in het cockpitbeeld en druk op **F** zodra het vizier oplicht. Hetzelfde bereik geldt voor de fles. Ook vanuit de volgcamera neemt **F** een cockpitfoto. De foto blijft in je browser. In multiplayer delen spelers de reddingsteller en de nieuwe oproepen.

Tijdens een vlucht laat **H** de drone afremmen en 180° draaien. Met de knop **Zeg Howest** kun je hetzelfde met je stem doen. De knop verschijnt op HTTPS of localhost als de browser lokale spraakherkenning ondersteunt. Je browser kan bij het eerste gebruik een taalpakket downloaden. [Lokale spraakherkenning](https://developer.mozilla.org/en-US/docs/Web/API/Web_Speech_API/Using_the_Web_Speech_API)

De autonome drones verkennen de kust. Civiele drones maken plaats voor de reddingsdrone en wijken uit voor ballonnen en meeuwen. Onder **Wat doen de drones en strandbezoekers?** zie je hun actuele beslissingen. Via **Civiele drones** kies je zes of twaalf toestellen, of de grote zwerm met 1.000 toestellen die elk een bestemming kiezen en onderling afstand houden.

De hoogtewaarschuwing kijkt tot 1,5 seconde vooruit. Ze projecteert de huidige snelheid en berekent de golf- en terreinhoogte onder het voorspelde pad. De waarschuwing toont de geschatte tijd tot de dalingsgrens. Bij het bereiken van de grens houdt de simulator de drone op veilige hoogte.

De kust loopt door naar nieuwe gebieden met terrein en obstakels. Elke speler heeft een eigen oranje waterboei en een blauwe landzender. De drone gebruikt automatisch het sterkste van beide signalen. **Verzet zender hier** verplaatst de waterboei boven zee of de landzender boven land. Je eigen landingsdek moet binnen bereik van de verplaatste zender blijven.

**Spatie** bevriest de simulatie en zet de waterboei en landzender van jouw drone terug op hun startposities. Druk opnieuw op **Spatie** of klik op **Herstart** om te hervatten met dezelfde posities en missievoortgang. Een drone die daardoor buiten bereik staat, keert automatisch terug. Een stop van de Golfwacht-module vereist een nieuwe oefening. De fysieke noodstop op de Hardwaretafel heeft een eigen vergrendeling.

Vlieg vanaf het dek rechtdoor naar de blauwe ring aan de kust en druk op **G** zodra de **Maanpoort** actief is. Op de maan schakelt je drone van draaiende rotors over op stuwmotoren. Vlieg naar de blauwe bakens en daal af in de lavatunnel. Halverwege gaat rechts een zijgrot naar een verticale schacht. De kustpoort brengt je terug naar zee. Bij een batterijstoring landt de drone op de maan op zijn huidige locatie. De stuwmotoren en hoogtebeveiliging zijn spelmodellen.

Vlak naast de Maanpoort hangt de oranje **Museumpoort**. Druk er op **G** en je gaat naar de [Plaza](https://quizthespire.com/plaza) op quizthespire.com, waar de poorten naar Spire Museum: After Hours, Museum 76 en terug naar Getij staan. Getij draait ook op [quizthespire.com/getij](https://quizthespire.com/getij/).

Het **Bosparcours** start met je vlucht. De maanpoort schakelt automatisch naar **Maanredding**. Bij terugkeer ga je verder met je bosparcours. Vlieg in volgorde door de paarse ringen. Daarna wordt de wandelaar of astronaut zichtbaar. Richt het cockpitbeeld op de persoon, vlieg tot binnen 18 spelmeter en druk op **F** om de missie af te ronden. Elke speler heeft zijn eigen voortgang.

Open **Instellingen → Hardwaretafel** op de lokale Go-server voor batterij, hoogte, verbinden, de grondtest en de fysieke noodstop. De pagina gebruikt de bestaande Go-koppeling voor Tello, Crazyflie of de app-brug. De ESP32-module kies je in **Module volgt**. [Hardwareproef en compatibiliteit](docs/hardware.md)

Vlieg op de maan naar links om de **Maanarena** te bereiken. De Titanrobot en Maanreus wisselen zwaardaanvallen, trappen en staartzwaaien af. Een oranje ring toont waar de volgende aanval aankomt. De vlieghulp voorspelt waar de drone de komende 1,6 seconde kan botsen en laat hem uitwijken of klimmen. Bij een automatische maanlanding vliegt de drone eerst uit de arena. Deze proef toont de voorspelling in de virtuele omgeving.

Vlieg van beide kanten door het midden van een gele hoepel. Na elke geldige passage verschijnt een nieuwe hoepel op een andere plek. In multiplayer delen de spelers de teller. De vlieghulp remt voor stammen, wanden en plafonds. In de grot kun je onder het dak door.

Met **Start fleszoektocht** stuur je tijdens de vlucht een verkenner langs de kust. Zoek ondertussen zelf naar de groene fles. De verkenner meldt een sector zodra de fles binnen zijn gesimuleerde camerakader blijft en vrij zichtbaar is. Bij slecht weer vliegt hij terug. Breng de fles binnen 18 spelmeter in je eigen cockpitbeeld en druk op **F**. In multiplayer delen de spelers dezelfde zoekopdracht. Na een geslaagde foto kun je opnieuw zoeken op een andere plek.

## Lokaal met Go

Met Go 1.22 of hoger start je vanaf de projectmap met **go run .**. Getij opent het adres van de gestarte server en toont het ook in de terminal. Is de poort bezet, sluit dan de vorige server of kies een andere poort met `go run . -listen 0.0.0.0:4177`. De zee gebruikt WebGL. De Go-server levert Babylon.js 8.0.0 lokaal.

Op GitHub Pages speel je solo. Voor automatisch LAN-multiplayer start elke speler **go run .** op de eigen laptop en opent Getij lokaal. De servers vinden elkaar via multicast op hetzelfde lokale netwerk; de oudste bereikbare server beheert de gedeelde zee en de andere servers sturen `/api/sea`-verkeer daarnaartoe. Bij de eerste netwerktoegang kan Windows om toestemming voor privé-netwerken vragen. Sta dat toe. Gastnetwerken met client isolation of netwerken die multicast blokkeren, kunnen automatische ontdekking verhinderen. Dan kan iedereen rechtstreeks het LAN-adres van de host openen, bijvoorbeeld **http://192.168.1.10:4175/**. Als de host wegvalt, verloopt de ontdekking na enkele seconden en wordt de lokale zee solo.

Getij toont **LAN** of **Solo** naast het aantal piloten. De gedeelde zee ondersteunt maximaal acht piloten. De LAN-proxy stuurt alleen `/api/sea` door: de hardwarepiloot blijft loopback-only en de DJI-brug blijft token-beveiligd. Een centrale server is nog niet ingericht; centrale multiplayer volgt later.

## Testen

Tijdens een zeevlucht kun je via **Activeer storing** een windstoot, regenbui, lage batterij of verlies van telemetrie simuleren. Wind en regen veranderen de golven voor alle spelers. Piloten en autonome drones keren terug en nieuw vertrek is geblokkeerd. De windstoot trekt na 18 simulatieseconden weg. Regen blijft tot een nieuwe oefening. Een lage batterij roept alleen jouw drone terug. Bij verlies van telemetrie blijft de uitkomst onbekend.

**npm test** controleert onder meer de vlieglogica, de kust en de routes voor 1.000 civiele drones. **go test -timeout 40s ./...** controleert de gedeelde missie, onafhankelijke piloten en de noodstop. Na een wijziging in `src/coast.mjs` werk je het gedeelde hoogteprofiel bij met **npm run coast:data**.

De zee gebruikt een vereenvoudigd hoogtemodel en regelgestuurde zwermbewegingen. De grens is een spelparameter. Een fysieke drone heeft meetruis, vertraging en een begrensde stijgsnelheid.
