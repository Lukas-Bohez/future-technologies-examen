# Golfwacht · de hardwaremodule

Een ESP32 met een MPU6050, een RGB-led, een passieve buzzer, een knop en optioneel een ultrasone afstandssensor. Je ziet en hoort hoe dicht de drone bij de golven komt. Hoe lager hij hangt, hoe sneller de led flikkert en de buzzer piept, zoals een parkeersensor. De knop is een noodstop voor de hele gedeelde zee. De module houdt ook zelf de stand van het toestel in de gaten: te schuin, omgeslagen, een botsing of een temperatuur buiten wat de drone aankan.

De firmware is geschreven in Go en gebouwd met [TinyGo](https://tinygo.org).

## Bedrading

Nagemeten op de module van Elias: ESP32-D0WD-V3 (revisie 3.0) op een DevKit met CP2102 (USB-poort COM3).

| Onderdeel | ESP32-pin | Opmerking |
|---|---|---|
| MPU6050 VCC / GND | 3V3 / GND | |
| MPU6050 SDA / SCL | GPIO 21 / 22 | adres 0x68 |
| RGB-led rood / groen / blauw | GPIO 25 / 26 / 27 | gemeenschappelijke anode aan 3V3 |
| Passieve buzzer | GPIO 33 | andere poot naar GND |
| Knop | GPIO 4 | andere poot naar GND, interne pull-up |
| Ultrasone sensor TRIG (optioneel) | GPIO 18 | HC-SR04 of 3,3 V-variant |
| Ultrasone sensor ECHO (optioneel) | GPIO 19 | bij een 5 V-HC-SR04 via een spanningsdeler, zie hieronder |

Geen enkele pin is een strapping-pin, dus flashen werkt met alles aangesloten. Bedraad je anders, pas dan de constanten bovenaan [firmware/main.go](firmware/main.go) aan. Voor een led met gemeenschappelijke kathode zet je `gemeenschappelijkeAnode` op `false`.

## Wat je ziet en hoort

De module werkt als een parkeersensor in alle richtingen. Ze krijgt de kleinste van twee afstanden: de vrije hoogte boven water of grond (`Gap`), en de afstand tot grond, een boom of een rotswand in elke richting (`Nabij`, berekend in `sea_coast.go`). Een muur opzij piept dus net zoals een golf eronder. In de grot piept ze daardoor bijna altijd: daar is alles dichtbij.

Boven de golven werkt de buzzer als de parkeersensor van een auto: één toon, die sneller piept naarmate de golftop dichterbij komt en blijft aanhouden vlak bij het water. Het tempo hangt af van twee dingen: hoeveel vrije hoogte er straks nog is, en hoe snel die top er is. Het snelste van de twee telt (`ParkeerInterval` in [golfwacht/patroon.go](golfwacht/patroon.go)). In de zee-demo kijkt de module **3 s vooruit**: de server rekent met dezelfde sinussen als de golven uit hoe laag de volgende top onder de drone komt. "Let op" klinkt daardoor al terwijl de drone nog ruim boven het water hangt, en niet pas als het te laat is. De rekensom en de bronnen staan in [docs/golfberekening.md](../docs/golfberekening.md).

| Toestand | Led | Buzzer |
|---|---|---|
| Opstarten | rood, groen en blauw na elkaar | opstartmelodie (drie stijgende noten) |
| Kalibreren (1 s stilhouden) | zwak wit | stil |
| Op het dek | cyaan ademend (blauw zonder brug) | stil |
| Veilig | groen | stil, zoals een auto zonder obstakel |
| Golfzone: de hoogst mogelijke golf (2,2 m) komt binnen 1,2 m | groen met gele flits | parkeersensor: piep elke seconde |
| Let op: binnen 3 s minder dan 1,85 m vrij | geel | piep elke 0,7 tot 0,3 s |
| Gevaar: binnen 1 s minder dan 1,45 m vrij | oranjerood, 10 Hz | piep elke 0,26 tot 0,14 s |
| Begrensd: de begrenzer houdt tegen (< 1,25 m) | rood/wit, 16 Hz | aanhoudende toon |
| Te schuin | paars flikkerend | 2,2 kHz |
| Failsafe stilhangen | blauw, 2 Hz | korte toon 1,9 kHz per seconde |
| Failsafe terugkeren | blauw/wit | dubbele piep 2,3 kHz |
| Failsafe landen | rood, 1 Hz | lage toon 800 Hz |
| Failsafe motoren uit | rood/blauw, 20 Hz | 3,5 kHz, 3 s doorlopend, daarna elke 2 s |

Daarnaast zijn er korte meldingen bij gebeurtenissen. Een gewone melding zwijgt als er een alarm loopt, want het alarm is belangrijker. De noodstop en een nieuwe failsafe klinken altijd.

| Gebeurtenis | Melding |
|---|---|
| Brug verbonden / brug weg | twee noten omhoog / omlaag |
| Opstijgen | glijtoon 1,2 → 2,8 kHz |
| Kalibratie klaar | korte glijtoon omhoog |
| Nieuwe oefening | vier snelle noten |
| Profiel gewisseld (lang drukken) | zoveel piepen als het profielnummer (1 = Mini 2 … 4 = Tello EDU) |
| Failsafe | drie dalende tonen |
| Noodstop | lange glijtoon 2,6 → 0,7 kHz, dan een lage toon |

Daarnaast is er een herinnering: staat de module zonder brug op het dek, dan klinken er elke 5 s twee dalende tonen. Zonder brug waarschuwt ze immers niet voor golven.

De grenzen zijn spelparameters, geen fabrieksgegevens. Een niveau wordt meteen strenger, maar wordt pas 0,05 m boven de grens weer milder. Zo springt het alarm niet heen en weer op een golftop. Met de eigen ultrasone sensor is er geen voorspelling, want die ziet geen golven die nog moeten komen.

### Luider maken

De firmware stuurt de buzzer al met de luidste instelling: een blokgolf van 50 % en de hoogste pinstroom van de ESP32 (~40 mA).

Een passieve buzzer is wel veel luider op zijn eigen resonantiefrequentie. Zoek die zo op (de module moet op het dek staan):

```bash
go run ./brug -toontest     # speelt 1,5 tot 5 kHz, twee keer; onthoud het luidste nummer
```

Zet die toonhoogte in `ParkeerHz` in [golfwacht/patroon.go](golfwacht/patroon.go) en flash opnieuw.

Nog luider kan alleen met hardware: een NPN-transistor (2N2222 of BC337) die de buzzer op 5 V schakelt:

```
VIN (5 V) ── buzzer + ── buzzer − ── collector
GPIO 33 ── 1 kΩ ── basis           emitter ── GND
```

Een magnetische buzzer (met spoeltje, de meeste uit sensorkits) krijgt er ook een diode (1N4148) over, met de streep naar 5 V. In de firmware verandert er niets.

## Failsafes

De module volgt de regel uit AGENTS.md: ze gaat enkel naar een strengere toestand (stilhangen < terugkeren < landen < motoren uit). Alleen **Nieuwe oefening** op de server heft ze op.

| Oorzaak | Wanneer | Gevolg |
|---|---|---|
| Knop | altijd (in de lucht al bij het indrukken) | landen, en de hele zee staat stil |
| Brug zwijgt 1 s / 3 s | in de lucht | stilhangen / terugkeren |
| Kanteling > max. van het profiel + 10°, 0,5 s lang | in de lucht | landen |
| Kanteling > 100°, 0,3 s lang | in de lucht | motoren uit |
| Schok > 4 g | in de lucht | motoren uit |
| Temperatuur buiten het profiel | in de lucht | landen |
| Bewegingssensor antwoordt niet | altijd | landen ("bij twijfel landen") |
| Noodstop of verbroken verbinding op de server | altijd | landen / terugkeren |

Meldt de module landen of strenger, dan zet de brug de gedeelde zee stil met dezelfde `stop` als de noodknop in de browser. De reden gaat mee, bijvoorbeeld *"Noodstop: golfwacht-module, module te schuin (landen)"*, en elk scherm toont ze tot iemand Nieuwe oefening kiest. Een vergrendeling die van de server zelf kwam (`noodstop-server`), stuurt de brug nooit terug. Na een herstart van de server wist de brug zo'n oude vergrendeling, zodat de nieuwe zee niet meteen stilvalt. Een knop die al ingedrukt is bij het opstarten (vastgelopen of verkeerd bedraad), telt pas mee nadat hij eens losgelaten is. Lang drukken (2 s) op het dek wisselt het droneprofiel.

## Echte afstand tot het water

De MPU6050 kan geen afstand meten. Dubbel integreren van de versnelling helpt niet: de fout groeit binnen enkele seconden tot meters, en de golven ziet hij nooit. Daarom heeft de module een **ultrasone sensor** die naar beneden kijkt. Ultrasoon werkt boven water goed, want water weerkaatst geluid. Zo meet men ook het waterniveau in tanks. Infrarood-ToF (VL53L0X/VL53L1X) en camera's zijn juist onbetrouwbaar boven water.

**Te kopen** (één van deze, alle met hetzelfde TRIG/ECHO-protocol):

| Sensor | Voeding | ECHO naar de ESP32 | Opmerking |
|---|---|---|---|
| HC-SR04P of RCWL-1601 | 3,3 V | rechtstreeks | eenvoudigst |
| HC-SR04 | 5 V (VIN-pin van het DevKit) | via een spanningsdeler: ECHO – 1 kΩ – GPIO 19 – 2 kΩ – GND | zit in veel sensorkits |
| JSN-SR04T / AJ-SR04M | 5 V | via dezelfde spanningsdeler | waterdichte kop, meet pas vanaf ~20 cm |

Een 5 V-ECHO rechtstreeks op de ESP32 kan de pin beschadigen: de ESP32 verdraagt maar 3,3 V.

**Hier helpt de MPU6050 de sensor:**

- **Kanteling.** Een schuine sensor meet schuin. De module rekent met afstand × cos(kanteling), de kleinste en dus voorzichtigste schatting. Boven 15° (de meethoek uit de datasheet) wordt de meting verworpen, want dan kijkt de sensor langs het water heen.
- **Temperatuur.** De geluidssnelheid hangt af van de luchttemperatuur: 331,3 + 0,606 × T m/s. Tussen 0 en 40 °C scheelt dat tot 4 % ten opzichte van de vaste 340 m/s uit de datasheet.

**Filter en twijfel.** Een spat of één echo van een golftop verandert het alarm niet, want de module neemt de mediaan van de laatste vijf metingen. Komt er 0,5 s geen bruikbare meting, dan is de module "blind". Ze wordt dan nooit milder en toont minstens **let op**. Valt de sensor helemaal uit (vijf keer na elkaar geen echo) terwijl hij de bron is in de lucht, dan volgt de failsafe **landen**.

**Grenzen** in echte meters, als spelparameters voor een demo boven een bak water:

| Niveau | Afstand tot het water |
|---|---|
| let op | < 0,60 m |
| gevaar | < 0,35 m |
| raak bijna | < 0,15 m |

**Bron kiezen.** Zodra de module een sensor ziet, wordt die de bron. Zonder sensor blijft alles zoals voordien en komt de hoogte uit de zee-demo. Met de brug kies je zelf:

```bash
go run ./brug -bron sim      # klasdemo: de browser-zee bepaalt de hoogte, ook met sensor eraan
go run ./brug -bron sensor   # de echte sensor bepaalt het alarm
```

Van bron wisselen tijdens de vlucht wordt geweigerd, want dat verandert waar de veiligheid op steunt.

Cijfers van de sensor komen uit de [ElecFreaks-datasheet van de HC-SR04](https://cdn.sparkfun.com/datasheets/Sensors/Proximity/HCSR04.pdf): 2 cm tot 4 m, meethoek 15°, triggerpuls van 10 µs, meetcyclus minstens 60 ms. De datasheet vraagt ook een vlak oppervlak van minstens 0,5 m². Een woelig wateroppervlak geeft dus meer verworpen metingen; daar dienen de mediaan en de blind-regel voor.

## Compatibiliteit met DJI

```bash
go run ./brug -profielen -massa 14   # 14 = gewogen massa van de module in gram
```

| Profiel | Massa | Max. kanteling | Werktemperatuur | Neerwaartse sensor | Bron |
|---|---|---|---|---|---|
| DJI Mini 2 | < 249 g | 40° (S) | 0 tot 40 °C | 0,5–10 m | [dji.com](https://www.dji.com/support/product/mini-2) |
| DJI Mini 3 | 248 g | 40° | −10 tot 40 °C | 0,5–10 m | [dji.com](https://www.dji.com/mini-3/specs) |
| DJI Mini 4 Pro | < 249 g | 35° | −10 tot 40 °C | 0,3–12 m | [dji.com](https://www.dji.com/mini-4-pro/specs) |
| Ryze Tello EDU | 87 g | niet vermeld | niet vermeld | niet vermeld | [ryzerobotics.com](https://www.ryzerobotics.com/tello-edu/specs) |

Gelezen op 7 december 2026. Wat Ryze niet vermeldt, vullen we in met de strengste DJI-waarde (bij twijfel strenger).

**Belangrijkste vaststelling:** elke DJI Mini weegt al 248 à 249 g. Met de module erop zit het toestel boven 250 g en valt het niet meer in klasse C0 (EU 2019/945). Een DJI Mini heeft ook geen open ingang voor externe sensoren: de module kan de piloot waarschuwen, maar het toestel niet zelf laten landen. De Tello EDU heeft wel marge en kan via de Tello SDK een `land` of `emergency` krijgen (UDP 8889).

## Bouwen, flashen en testen

Nodig: Go 1.26 of hoger, [TinyGo 0.45](https://github.com/tinygo-org/tinygo/releases) en esptool (`pip install esptool`).

```bash
cd hardware
go test ./...                                         # logica, zonder hardware
tinygo flash -target ./esp32-golfwacht.json ./firmware
```

De ingebouwde flasher van TinyGo (`-target=esp32-coreboard-v2`) haalt op dit DevKit de sync met de bootloader niet. Daarom erft [esp32-golfwacht.json](esp32-golfwacht.json) alles van dat target, maar flasht het met esptool. esptool lukt hier elke keer. Het target zoekt de poort zelf via de USB-chip (CP2102, `10c4:ea60`). Heeft je bordje een andere USB-chip, geef dan `-port COM5` mee.

Schrijf `-target ./esp32-golfwacht.json` met een spatie. Windows PowerShell 5.1 knipt `-target=./esp32-golfwacht.json` op de punt. TinyGo krijgt dan een verkeerde bestandsnaam en meldt het misleidende *"did you forget the {hex} token"*. Stopt `go run ./brug` niet eerst, dan is COM3 bezet en mislukt het flashen.

Met de zee-demo (in de projectmap `go run .`, daarna in een tweede terminal):

```bash
cd hardware
go run ./brug                     # vindt de poort zelf als er maar één is
go run ./brug -poort COM3 -server http://192.168.1.10:4175
go run ./brug -slot 2               # bewaak de piloot op dek 2 (standaard: wie er vliegt)
go run ./brug -proef              # zonder server: proefvlucht van 30 s langs elk niveau
go run ./brug -toontest           # welke toon klinkt het luidst op jouw buzzer?
```

De gedeelde zee heeft tot 8 piloten. De brug bewaakt de piloot die vliegt, met het laagste dek. Een noodstop van de module of van een scherm zet de hele zee stil, en elk scherm toont waarom. Valt de module weg terwijl de piloot vliegt (USB-kabel los, of 2 s geen STATUS omdat ze vastliep), dan zet de brug de zee ook stil.

## Testen

```bash
go test ./...                                              # alle tests, ook de storingen hieronder
go test -run=^$ -fuzz=FuzzWacht -fuzztime=60s ./golfwacht  # willekeurige rommel, 1 minuut
```

De tests dekken niet alleen het gewone verloop. [golfwacht/storing_test.go](golfwacht/storing_test.go) en de brugtests testen wat er misgaat:

- een bevroren of uitgevallen bewegingssensor;
- een herstart in de lucht zonder kalibratie;
- een verouderde voorspelling, een haperende lus en een kort contact op de knop;
- een server die rommel, een foutcode of niets terugstuurt;
- rommel op de seriële lijn.

`FuzzWacht` stuurt miljoenen willekeurige reeksen en controleert na elke stap de veiligheidsregels: een failsafe wordt nooit milder zonder RESET, 3 s zonder brug in de lucht is altijd terugkeren, enzovoort.

### Zelf testen op de module

Start server en brug, vlieg in de zee-demo, en lok telkens één storing uit. Daarna **Nieuwe oefening**.

| Doe dit | Je moet zien en horen |
|---|---|
| Druk op de knop | dalende toon, rood 1 Hz; de zee staat stil met "knop op de module" |
| Stop de brug (Ctrl+C) | na 1 s blauw knipperend en een korte toon 1,9 kHz (stilhangen), na 3 s blauw/wit en een dubbele piep 2,3 kHz (terugkeren) |
| Stop de server | hetzelfde als hierboven |
| Trek de USB-kabel van de module uit | de brug zet de zee stil met "golfwacht-module losgekoppeld (USB)" en stopt; vliegen zonder golfwacht mag niet |
| Trek de SDA-draad van de MPU6050 los | landen; de zee staat stil met "bewegingssensor antwoordt niet" |
| Hou de module schuiner dan 45° (Mini 4 Pro: 35° + 10° marge), 0,5 s lang | landen, "module te schuin" |
| Leg de module ondersteboven | motoren uit, rood/blauw stroboscoop |
| Tik hard op de tafel naast de module | motoren uit, "schok groter dan 4 g" |
| Hou de knop ingedrukt terwijl je de USB-kabel insteekt | de knop doet niets tot je hem loslaat |
| Beweeg de module terwijl ze opstart | zwak wit tot ze stil ligt; daarna de kalibratietoon |
| Herstart de server terwijl de zee stilstaat | de brug merkt de herstart en heft de oude noodstop op |

## Via Wi-Fi (Arduino-ESP32)

Zonder USB-kabel naar de pc. Op de ESP32 draait dan de Arduino-firmware in [golfwacht-wifi/](golfwacht-wifi/) in plaats van de TinyGo-firmware. Die meet en schakelt enkel: elke 10 ms stuurt ze de ruwe metingen per UDP naar de brug. **De beslissingen neemt hetzelfde Go-pakket `golfwacht`, met alle tests, maar dan in de brug op de pc.** Zo gelden alle niveaus, klanken en failsafes ongewijzigd.

1. **Arduino-ESP32 installeren**: Arduino IDE 2, dan bij *Boards Manager* "esp32 by Espressif Systems" (versie 3.x). Bord: *ESP32 Dev Module*.
2. **Netwerk invullen**: kopieer `golfwacht-wifi/geheim.voorbeeld.h` naar `geheim.h` (staat in `.gitignore`). Enkel 2,4 GHz; eduroam werkt niet, een gsm-hotspot wel.
3. **Flashen**: open `golfwacht-wifi/golfwacht-wifi.ino` en klik *Upload*. Seriële monitor op 115200 toont het IP en "brug gevonden".
4. **Brug starten** op een pc in hetzelfde netwerk: `go run ./brug -wifi :4210` (Windows vraagt één keer om de firewall toe te laten: kies *Privé netwerk*).

**Samen spelen**: elke module een eigen poort (`BRUG_POORT` in `geheim.h`) en een eigen brug, allemaal op dezelfde pc: `go run ./brug -wifi :4210 -slot 0`, `go run ./brug -wifi :4211 -slot 1` ... Geen laptop per speler meer nodig.

**Welke drone volgt de module?** Kies het in het spel bij *Module volgt*: elke drone draagt een naamkaartje (*Speler 1*, *Speler 2* ...), en *module* staat bij de drone die gevolgd wordt. Op *Automatisch* volgt de module het laagste dek dat vliegt. `-slot` bij de brug gaat altijd voor op die keuze. Met het vinkje *Piepen* hoort elke speler de parkeersensor uit de eigen luidsprekers, ook zonder module. Vinkt de gevolgde speler het uit, dan zwijgt ook de buzzer van de module (`GELUID uit`); het licht blijft, en alarmen van een failsafe, kanteling of noodstop klinken altijd. *Module volgt: Uit* zet de module voor iedereen stil.

Wat de led doet zonder brug: **blauw knipperen** = nog aan het verbinden. **Rood knipperen met een piep per seconde** = de brug antwoordt al 1 s niet meer. De echte beveiliging zit in de brug: krijgt die 2 s geen metingen, dan zet ze de zee stil met *"golfwacht-module antwoordt niet (vastgelopen of Wi-Fi weg?)"*.

Protocol (UDP, één bericht per pakket):

```
module -> brug   G <ms sinds opstart> <14 bytes MPU6050 in hex, of -> <knop 0|1> <echo in µs, of ->
brug -> module   UIT <rood> <groen> <blauw> <toon in Hz, 0 = stil>
```

De brug aanvaardt een module per poort; een tweede toestel telt pas als de eerste 2 s stil is. Kapotte, dubbele of te laat aangekomen pakketten veranderen niets ([brug/wifi_test.go](brug/wifi_test.go)). Het netwerk is niet versleuteld buiten het Wi-Fi-wachtwoord: gebruik je eigen hotspot, geen open netwerk.

## Serieel protocol (115200 baud, één regel per bericht)

Van de brug naar de module: `MODUS dek|vlucht|stil|verbinding_weg`, `GAP <vrije hoogte>`, `KAM <voorspeld> <s tot de top> <vrij boven de hoogste golf>`, `BRON sim|sensor`, `TOON <hz> <ms>` (enkel op het dek), `RESET`, `PROFIEL mini2|mini3|mini4pro|telloedu`, `KALIBREER`, `GELUID uit|aan` (parkeersensor stil; alarmen blijven), `PING`.

Van de module naar de brug, vijf keer per seconde:

```
STATUS niveau=letop failsafe=geen reden=- modus=vlucht gap=2.31 voorspeld=1.62 totkam=1.4 kam=0.95 bron=sim sensor=geen kanteling=1.4 g=1.00 temp=24.0 profiel=mini4pro brug=ok imu=ok
```

`sensor` is `geen` (nooit een echo gezien), `ok`, `blind` (0,5 s niets bruikbaars) of `defect`. `afstand=ver` betekent: verder dan 4 m.

Daarnaast `READY`, `FAILSAFE <toestand> <reden>`, `KNOP noodstop`, `PROFIEL …` en `LOG …`. Ongeldige regels (ook `GAP NaN`) worden geweigerd en tellen niet als teken van leven.

## Mappen

- [golfwacht/](golfwacht/): alle logica, zonder hardware, met tests.
- [firmware/](firmware/): de TinyGo-laag die pinnen leest en zet.
- [brug/](brug/): koppelt de server en de seriële poort, of een module via Wi-Fi (`-wifi`).
- [golfwacht-wifi/](golfwacht-wifi/): Arduino-firmware voor de module via Wi-Fi.
