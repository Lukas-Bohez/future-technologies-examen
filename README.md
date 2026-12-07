# Getij · reddingsdrones aan de kust

Getij is een Babylon.js-vliegsimulator voor bezoekers van een roboticalabo. Eén voxelwereld: zee met golven, strand, duinen, een bos en een vuurtoren op de rotsen. Negen mensen wachten op hulp: zwemmers in nood, gewonden op het strand, iemand op de rotsen en een verdwaalde wandelaar in het bos. Bestuur je eigen oranje drone, vlieg boven een rood baken en maak een foto om hulp te sturen. De hoogtebeveiliging houdt je weg van golven, bomen, de vuurtoren en hoofden. Kies 64, 256 of 1.000 toestellen inclusief je eigen drone.

**[Speel Getij](https://lukas-bohez.github.io/future-technologies-examen/)** · [Demovideo (70 s)](docs/getij-demo.webm) · [Pitch van drie minuten](docs/pitch.md)

[DJI-compatibiliteit en Go-tafelproef](docs/hardware.md) · [Testverslag](docs/testverslag.md) · [AI-verantwoording](docs/ai-verantwoording.md)

## Bediening

Start de vlucht. Met **Z/S** kantel je de neus en vlieg je voor- of achteruit. Met **Q/D** vlieg je zijwaarts. **E/A** regelt de hoogte. **↑/↓** stuurt de pitch met kleinere uitslag en **←/→** draait de neus. **F** maakt een foto: iemand is gered als die in beeld is en je tussen 3 en 14 m boven het hoofd hangt. Lager is gevaarlijk, hoger is onherkenbaar. Richtingen volgen de neus van de drone. Bij loslaten vlakt de drone af en remt geleidelijk. Op een touchscreen kun je de knoppen vasthouden. Bij weinig vrije hoogte knipperen het lampje en de melding. De hoogtebeveiliging rekent met 1,2 spelmeter vrije ruimte onder de romp. Spatie bevriest de oefening. Alleen **Nieuwe oefening** heft de noodstop op.

## Lokaal met Go

Met Go 1.22 of hoger start je vanaf de projectmap met **go run .**. Open [Getij](http://127.0.0.1:4175/) in je browser. De zee gebruikt WebGL en haalt Babylon.js 8.0.0 op via jsDelivr.

Voor de gedeelde zee start je op één laptop **go run . -listen 0.0.0.0:4175**. Gebruik een vertrouwd klasnetwerk waarop de host bereikbaar is. Open op beide laptops hetzelfde adres, bijvoorbeeld **http://192.168.1.10:4175/ocean.html** met het LAN-IP van je host. Wie als eerste de vlucht start, bestuurt de oranje drone. Beide schermen tekenen de zwerm met dezelfde golfklok. Iedereen kan de noodstop bedienen. Na twee seconden zonder stuurbericht neemt de simulator over en landt de drone op het dek, ook als niemand meer meekijkt. Kies Nieuwe oefening om opnieuw te beginnen.

Op GitHub Pages draait elke browser zelfstandig. In de gedeelde zee rekent de Go-server met dezelfde kust (`coast.go`), dus ook daar vlieg je tot in het bos. Wie gered is, telt voorlopig per scherm.

## Testen

Tijdens een zeevlucht kun je via **Activeer storing** een windstoot, regenbui, lage batterij of verlies van telemetrie simuleren. De eerste drie breken de vlucht af en sturen de oranje drone terug naar het drijvende dek. Bij verlies van telemetrie verdwijnt de drone uit beeld en blijft de uitkomst onbekend.

**npm test** controleert de vlieglogica, waaronder 2.400 stappen dalen boven bewegende golven. **go test -timeout 30s ./...** controleert onder meer twee gelijktijdige clients en de noodstop van een vloot met 1.000 toestellen.

De zee gebruikt een vereenvoudigd hoogtemodel en regelgestuurde zwermbewegingen. De grens is een spelparameter. Een fysieke drone heeft meetruis, vertraging en een begrensde stijgsnelheid.
