# Golfberekening: hoe hoog moet een drone boven zee blijven?

De golfwacht waarschuwt eerst op basis van wat het water **gaat** doen, en pas daarna op basis van de afstand nu. Dit document legt de rekensom uit. De code staat in `hardware/golfwacht/golf.go`, `sea_room.go` (`voorspel`) en `hardware/brug/main.go` (`proefZee`).

## 1. Eén golf is een sinus

Lineaire golftheorie (Airy) beschrijft één regelmatige golf als een sinus. Het wateroppervlak η op tijd t en plaats x is:

```
η(t) = H/2 · sin(2π·t/T − 2π·x/L)
```

| Grootheid | Formule | Betekenis |
|---|---|---|
| H | | golfhoogte, van dal tot top |
| T | | periode in seconden |
| Kamhoogte | H/2 | hoe ver de top boven het gemiddelde zeeniveau ligt |
| Stijgsnelheid van het water | (H/2)·(2π/T) = **π·H/T** | hoogst wanneer de sinus door nul gaat |
| Golflengte (diep water) | L = g·T²/2π | |
| Golfsnelheid (diep water) | c = g·T/2π | |

De stijgsnelheid is het belangrijkste getal voor een drone. Een golf van 2 m met een periode van 5 s tilt het water met π·2/5 = 1,26 m/s op. Wie te laat reageert, verliest per seconde zoveel hoogte.

## 2. Op zee is niet elke golf even hoog

Een weerbericht geeft de **significante golfhoogte Hs**: het gemiddelde van het hoogste derde van de golven. Volgens de Rayleigh-verdeling is de hoogste golf uit ongeveer 1000 golven:

```
Hmax ≈ 1,86 · Hs
```

Bij een periode van 8 s zijn 1000 golven ruim 2 uur. Een drone die een kwartier boven zee hangt, ziet die golf dus niet elke vlucht, maar je rekent er wel mee. Kanttekening: Forristall (1978) toonde dat Rayleigh de hoogste golven in een echte storm wat **overschat**. Voor veiligheid is dat de goede kant.

## 3. Veilige hoogte

`VeiligeHoogte` in `golf.go` telt drie dingen op, boven het gemiddelde zeeniveau:

```
veilig = Hmax/2  +  (π·Hmax/T) · reactietijd  +  marge
         hoogste top   wat het water stijgt         romp + meetfout
                       terwijl je reageert
```

### Voorbeeld 1: kalme zee (getest in `golf_test.go`)

Neem Hs = 1 m, T = 5 s, een reactietijd van 0,5 s en een marge van 0,5 m:

- Hmax = 1,86 × 1 = **1,86 m**
- top = 1,86 / 2 = **0,93 m**
- stijgsnelheid = π × 1,86 / 5 = **1,17 m/s**, dus 0,58 m in 0,5 s
- veilig = 0,93 + 0,58 + 0,5 = **2,01 m** boven het gemiddelde zeeniveau
- golflengte = 9,81 × 25 / 2π = 39 m

### Voorbeeld 2: storm voor de Belgische kust (nog te controleren)

Een ouder rapport over 1996–2005 noemt voor Oostende een 10-jaarlijkse Hs van 4,25 m bij een piekperiode Tp van 9,87 s. Die cijfers komen uit een zoekresultaat over de VLIZ-bibliotheek. Het precieze rapport moet nog nagelezen worden voor we ze in code gebruiken.

- Hmax = 1,86 × 4,25 = **7,91 m**
- top = **3,95 m** boven het gemiddelde zeeniveau
- stijgsnelheid = π × 7,91 / 9,87 = **2,52 m/s**
- veilig (0,5 s reactie, 0,5 m marge) = 3,95 + 1,26 + 0,5 = **5,71 m**
- golflengte = 152 m, snelheid 15,4 m/s

Kanttekening: de Belgische kust is ondiep. De formules voor diep water overschatten daar de golflengte, en zware golven breken eerder. Voor een drone die er laag over vliegt blijft de som wel voorzichtig.

Een DJI Mini 4 Pro mag tot 10,7 m/s wind aan (`profiel.go`), en bij zo'n storm waait het veel harder. De drone mag dan dus niet opstijgen. De berekening laat vooral zien hoe snel het water je inhaalt.

## 4. De zee in de demo

De voxelzee in `sea_room.go` is een som van twee sinussen. Daarom is niet elke top even hoog:

```
η = 1,6 · sin(… − 1,1·t) + 0,65 · sin(… − 0,7·t)     (afgerond op 0,2 m)
```

| | Golf 1 | Golf 2 | Samen |
|---|---|---|---|
| Amplitude (= top) | 1,6 m | 0,65 m | ≤ 2,25 m, afgerond **2,2 m** (`seaMaxKam`, getest) |
| Periode 2π/ω | 5,71 s | 8,98 s | |
| Hoogste stijgsnelheid A·ω | 1,76 m/s | 0,46 m/s | ≤ 2,2 m/s |

Een drone met 1 m tussen de romp en de hoogste top is dus in een halve seconde zijn marge kwijt. Daarom kijkt de server vooruit.

## 5. Vooruitkijken: de voorspelling

De server rekent bij elke tik (`voorspel` in `sea_room.go`) met **dezelfde sinussen** 3 s vooruit, in stappen van 0,1 s. Daarbij gaat hij ervan uit dat de drone blijft hangen. De brug stuurt het resultaat naar de module:

```
KAM <voorspeld> <totKam> <kam>
```

- **voorspeld**: de kleinste vrije hoogte in de komende 3 s.
- **totKam**: na hoeveel seconden die komt.
- **kam**: de vrije hoogte boven de hoogst mogelijke golf. Het plafond is 2,2 spelmeter bij rustig weer. Het gedeelde weermodel gebruikt bij een windstoot een plafond van 3,8 spelmeter en bij regen 3,2 spelmeter.

De module kiest het niveau zo (grenzen in meter vrije hoogte, `ZeeGrenzen`):

| Niveau | Wanneer | Geluid (parkeersensor) |
|---|---|---|
| golfzone | kam < 1,2: een zware golf kan je raken, de volgende nog niet | piep elke seconde |
| let op | voorspeld < 1,85, of nu al < 1,85 | piep elke 0,7 tot 0,3 s |
| gevaar | voorspeld < 1,45 **en** de top komt binnen 1 s, of nu al < 1,45 | piep elke 0,26 tot 0,14 s |
| begrensd | nu < 1,25: de begrenzer houdt de drone tegen | aanhoudende toon |

Elke overgang heeft 0,05 m hysterese, zodat het niveau niet heen en weer springt.

Het tempo werkt zoals bij een parkeersensor. Binnen een niveau wordt het sneller op twee manieren, en het snelste van de twee telt:

- **Hoogte:** hoe minder vrije hoogte er komt. Bij let op loopt het van 0,7 s (1,85 m) naar 0,3 s (1,45 m).
- **Tijd:** hoe sneller de top er is. Bij let op is dat `0,15 s + 0,2 × seconden tot de top`.

Een strenger niveau piept altijd sneller dan het mildere; `TestParkeerInterval` controleert dat.

De 3 s vooruitkijken en de grenzen zijn **spelparameters**, geen fabrieksgegevens. Ze zijn lang genoeg om te reageren en kort genoeg om niet altijd te piepen.

### Het effect, gemeten

`TestProefDoorDeModule` (in `hardware/brug/main_test.go`) laat de echte modulelogica een vaste proefvlucht vliegen. De vlucht duurt 30 s boven twee sinussen: 0,4 m met 3 s periode en 0,6 m met 10 s periode. Resultaat:

- **let op** klinkt na 6,7 s;
- de vrije hoogte zakt pas na 9,7 s onder 1,85 m.

De waarschuwing komt dus **3,0 s eerder** dan zonder voorspelling. Vroeger was de eerste piep pas bij "gevaar" te horen. Dat was te laat.

Met de echte ultrasone sensor (`BRON sensor`) is er geen voorspelling: die ziet geen golven die nog moeten komen. De module gebruikt dan de sensorgrenzen uit `afstand.go`.

## Bronnen

- U.S. Army Corps of Engineers, *Coastal Engineering Manual*, deel II, hoofdstuk 1 (golfstatistiek, Rayleigh, Hmax/Hs): <https://coastalengineeringmanual.tpub.com/Part-II-Chap1/Part-II-Chap10080.htm>
- Coastal Wiki, *Statistical description of wave parameters*: <https://marinespecies.org/traits/wiki/Statistical_description_of_wave_parameters>
- Bosboom & Stive, *Coastal Dynamics*, appendix A: lineaire golftheorie: <https://geo.libretexts.org/Bookshelves/Oceanography/Coastal_Dynamics_(Bosboom_and_Stive)/11%3A_Appendix_A_-_Linear_wave_theory>
- D. Apsley, *Linear wave theory* (cursusnota's, University of Manchester): <https://personalpages.manchester.ac.uk/staff/david.d.apsley/lectures/hydraulics3/WavesLinear.pdf>
- ECMWF, *Notes on the maximum wave height distribution*, over waar Rayleigh afwijkt (Forristall): <https://www.ecmwf.int/sites/default/files/elibrary/2015/10185-notes-maximum-wave-height-distribution.pdf>
- Golfmetingen Vlaamse kust (Meetnet Vlaamse Banken): <https://www.vlaanderen.be/datavindplaats/catalogus/zeewatertemperatuur-zoutgehalte-zuurtegraad-golfhoogte-en-windsnelheid-aan-zee>
