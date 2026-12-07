# Hardware en DJI-compatibiliteit

De Go-server voor de openbare demo simuleert de vlucht. Voor een afzonderlijke tafelproef ontvangt Dronebench telemetrie en toont de metingen als JSON.

| Toestel | Programmeerinterface | Stand van de koppeling |
|---|---|---|
| Ryze Tello EDU | Tello SDK 2.0 levert Tello State via UDP. | Dronebench leest batterij en hoogte. De UDP-proef gebruikt een nepzender. Een tafelproef met een echte Tello EDU staat nog open. |
| DJI Mini 3 | DJI Android Mobile SDK V5 met een ondersteunde zender, onder meer de RC-N1. | Kandidaat voor een Android-proef. Verifieer model, zender en firmware aan de hand van de SDK-versie. De Android-koppeling moet nog worden gebouwd en getest. |
| DJI Mini 3 Pro en Mini 4 Pro | Ook opgenomen in de officiële Android MSDK V5-lijst. Zender en firmware hangen af van het model. | Dezelfde Android-route. Controleer ondersteuning per functie. |
| DJI Mini 4K en Mini 2 SE | De officiële MSDK V5-lijst vermeldt deze modellen niet. | Voor deze modellen rekenen we op de simulatie en de gewone DJI-app voor het toestel. |

[DJI MSDK V5 en firmwaretabellen](https://developer.dji.com/doc/mobile-sdk-tutorial/en/index.html) · [Ryze Tello SDK 2.0](https://dl-cdn.ryzerobotics.com/downloads/Tello/Tello%20SDK%202.0%20User%20Guide.pdf)

Voor de DJI Mini-route leest een Android-app de SDK-metingen uit en kan die als telemetrie aan Go doorgeven. Het UDP-formaat van Ryze wordt alleen door Dronebench gebruikt.

## Proefopstelling rond €250

| Route | Beschikbaarheid gecontroleerd op 7 december 2026 | Keuze voor de proef |
|---|---|---|
| Ryze Tello EDU | Een Belgische aanbieder vermeldt €159,99 en vraagt om leverdata op te vragen. De voorraad is dus onbevestigd. [Robyns](https://robyns.be/nl/product/518629/dji/ryze-tech-tello-edu-drone-quadrocopter-rtf-luchtfotografie) | Als Howest een Tello EDU kan uitlenen, sluit die direct aan op de bestaande Go-tafelproef. |
| DJI Mini 3 met RC-N1 | Een Belgische aanbieder vermeldt €339,99 voor het pakket met zender. [Selexion](https://www.selexion.be/nl/pr/dji-mini-3-rc-n1-controller-1/product-sheet#page=1) | Voor een DJI Android-proef is dit een gedocumenteerde combinatie. Als referentie vermeldt DJI voor MSDK 5.18.0 dronefirmware 01.00.05.00 en RC-N1-firmware 04.16.05.00. [DJI MSDK-release notes](https://developer.dji.com/doc/mobile-sdk-tutorial/en/index.html) |

Controleer bij een geleend of tweedehands toestel het exacte model, de meegeleverde zender, beide firmwareversies en de staat van de batterij. De SDK-tabel bevestigt de combinatie. De motorstop en de verbinding vragen een afzonderlijke tafelproef.

## Tafelproef

1. Draai vanuit de examenmap `go run ./cmd/dronebench -sample cmd/dronebench/testdata/tello-state.txt`. Dit synthetische pakket geeft 74% batterij en 0 m hoogte. De hoogte komt uit Tello State en wordt omgerekend van centimeters naar meters.
2. Gebruik voor de proef met een toestel het lokale wifi-IP van de laptop als `-listen`-adres, gevolgd door `:8890`. Stel `-source` in op het IP van de Tello EDU. Dronebench ontvangt alleen. De Tello moet via de gedocumenteerde SDK-procedure al in SDK-modus staan. Laat het toestel op tafel en houd de motoren uit.
3. Vergelijk de batterijwaarde met de waarde van de bediening. Onderbreek de verbinding en controleer dat Dronebench na twee seconden eenmaal **onbekend** meldt zonder de oude hoogte en batterij te herhalen. Noteer toestelmodel, firmware en gemeten waarden.

De browsernoodstop grijpt in op de virtuele vlucht. Een fysieke demonstratie vereist een apart geteste overname met de zender en een afgebakende proefzone. Controleer vooraf de toestelhandleiding en de locatie. De Belgische OPEN-categorie verbiedt overvliegen van bijeenkomsten van mensen. [FOD Mobiliteit · opleiding A1/A3](https://mobilit.belgium.be/nl/file/11722/download?token=ssQBAwSw#page=57) · [Droneguide](https://map.droneguide.be/)

Het Tello-pilootprototype in `internal/tello` wordt met een nepdrone getest. De aparte hardwareroute is bereikbaar op de servercomputer. De knop in de gedeelde zee stopt de simulatie. De log van het prototype rapporteert een stopverzoek met onbevestigde motorstatus. Test een fysieke noodstop en overname afzonderlijk op de testopstelling voordat een toestel wordt vrijgegeven voor vlucht.

## Status lezen vanuit Babylon

Start de Go-server met `go run . -tello-listen <wifi-ip-laptop>:8890 -tello-source <ip-drone>`. Gebruik daarbij één ontvanger voor poort 8890. Vraag vanuit de lokaal gehoste interface `GET ./api/hardware/telemetry` op. Voor de openbare GitHub Pages-demo is deze route afwezig.

| Status | JSON-velden | Weergave |
|---|---|---|
| `ontvangen` | `battery_percent`, `height_m` | De laatste batterij- en hoogtemeting |
| `onbekend` | `reason` | Nog geen geldige meting of de verbinding is weg. Verberg oude waarden. |
| `uitgeschakeld` | Alleen `status` | De server is gestart zonder UDP-ontvanger. |

De route levert de laatst ontvangen waarden als JSON met `Cache-Control: no-store`. De hoogtemeting is de door de Tello gemelde hoogte. Getij berekent zijn virtuele afstand boven water apart.

De twee seconden worden gemeten vanaf ontvangst door Go. Tello State vermeldt geen afzonderlijke zendtijd of volgnummer per pakket. Gebruik deze proef om de ontvangstroute te beoordelen. De vergelijking met de zender en een test op het fysieke toestel zijn aparte metingen.

## Repetitie zonder toestel

Start `go run . -bench-mock` en open [de Hardwaretafel](http://127.0.0.1:4175/hardware.html). Kies **Verbind met toestel**, **Test noodstop op de grond** en daarna **Noodstop**. De pagina markeert deze sessie als oefening. De knoppen spreken een nep-Tello op de servercomputer aan.

### Repetitie met wegvallende telemetrie

1. Start `go run . -tello-listen 127.0.0.1:8890`.
2. Open [de Hardwaretafel](http://127.0.0.1:4175/hardware.html). Als alternatief kun je [de JSON-route](http://127.0.0.1:4175/api/hardware/telemetry) rechtstreeks openen.
3. Draai in een tweede terminal `go run ./cmd/dronebench -demo-to 127.0.0.1:8890`. De batterij gaat van 74% naar 15%, het signaal valt vier seconden weg en komt terug op 14%. Tijdens de onderbreking verdwijnen de batterij- en hoogtewaarden. De zender gebruikt synthetische Tello State-pakketten op het lokale loopback-adres.

De Hardwaretafel kan de hardwarepiloot lokaal verbinden, een grondtest aanvragen en de noodstop bedienen wanneer de server voor de hardwareproef geconfigureerd is. Bij de DJI-brug haalt de pagina de meetwaarden uit de lokale pilotstatus. Beoordeel een motorstop aan het fysieke toestel. De status op de pagina bevestigt de vergrendeling van de server.

## Vliegproef met de Tello EDU (bediening)

Dit gaat verder dan de tafelproef: de server stuurt de drone ook. Alles loopt door dezelfde veiligheidspoort als de simulatie (`internal/safety`, de Go-versie van `src/flight-safety.mjs`).

```bash
go run . -tello-listen <wifi-ip-laptop>:8890 -tello-source 192.168.10.1 -tello-cmd 192.168.10.1:8889              # niet gewapend
go run . -tello-listen <wifi-ip-laptop>:8890 -tello-source 192.168.10.1 -tello-cmd 192.168.10.1:8889 -tello-arm   # proefzone
```

De bediening gebeurt met `POST /api/hardware/pilot`, alleen vanaf de servercomputer zelf, met een body als `{"action": "connect"}`. De stappen:

1. `connect`: zet de Tello in SDK-modus. De motoren blijven uit.
2. `test-kill`: stuurt `emergency` terwijl de drone op de grond staat. Pas als de drone `ok` antwoordt, mag hij opstijgen.
3. `takeoff`: lukt enkel als alles klopt:
   - de server is gestart met `-tello-arm`;
   - de noodstop is getest;
   - de telemetrie is vers;
   - de batterij staat op minstens 50%;
   - het weer is goed. De Tello meet zelf geen wind of regen: geef die door met `{"action": "weather", "wind_mps": 2, "raining": false}`.
4. Sturen gebeurt met `{"action": "rc", "rc": "lr fb ud yaw"}`. Elke waarde ligt tussen -100 en 100 en wordt begrensd tot 30. Boven 1,5 m stijgt de drone niet verder, en boven 1,65 m duwt de server hem terug naar beneden. Dat is de grens uit de hackathonregels.

Elke `rc` of `heartbeat` telt als teken dat de piloot er nog is:

| Situatie | Wat de piloot doet |
|---|---|
| 1 s geen teken | Stilhangen. |
| 3 s geen teken | Landen. |
| Telemetrie weg | Blind landen, en `land` blijven herhalen. |
| Batterij op 20% | Landen. |

**Twee aparte noodstops.** De noodstop in de browserdemo stopt alleen de simulatie. Voor de echte drone gebruik je `{"action": "kill"}`. Die:

- stuurt drie keer `emergency`;
- werkt ook als de server niet gewapend is;
- blijft vergrendeld tot je de server herstart.

In de lucht valt de drone dan. Voor een gewone landing gebruik je `land`.

Tests zonder toestel: `go test ./internal/tello/` gebruikt een nep-Tello over UDP op loopback.

Voor DJI Mini-drones loopt hetzelfde via een Android-app: zie [dji-bridge.md](dji-bridge.md).
