# Crazyflie 2.1 (de hackathondrone)

De hackathon levert een Crazyflie 2.1. Die praat niet over wifi zoals de Tello, maar via een Crazyradio-dongle in de laptop en de Python-bibliotheek [cflib](https://www.bitcraze.io/documentation/repository/crazyflie-lib-python/master/). `tools/crazyflie/bridge.py` koppelt hem aan de Go-server via dezelfde app-brug als de DJI-route. Zo gelden dezelfde regels als voor de Tello en de DJI:

- opstijgen enkel met `-tello-arm`, en pas na een noodstoptest op de grond;
- verse telemetrie en minstens 50% batterij;
- piloot weg: na 1 s stilhangen, na 3 s landen;
- telemetrie weg: blind landen;
- sticks begrensd tot 30, en **nooit hoger dan 1,5 m** (hackathonregel). Erboven duwt de server hem terug naar beneden.

**Stand:**

| Onderdeel | Stand |
|---|---|
| Brug en serverregels | Getest met een gesimuleerde Crazyflie tegen de echte Go-server (`tools/crazyflie/test_bridge.py`). |
| `CrazyflieCraft` (cflib) | Geschreven, nog niet getest op een echte Crazyflie. |
| Proef met een echte Crazyflie | Nog niet gebeurd. |

## Nodig

- Crazyflie 2.1 met een **Flow deck v2**. De brug stuurt hover-setpoints (snelheid en hoogte). Zonder Flow deck kent de Crazyflie zijn hoogte en positie niet.
- Crazyradio PA of 2.0, met de USB-driver van Bitcraze. [Installatie](https://www.bitcraze.io/documentation/repository/crazyradio-firmware/master/building/usbwindows/)
- Python 3.10 of hoger en `pip install cflib`.
- De radio-URI van je Crazyflie (standaard `radio://0/80/2M/E7E7E7E7E7`; kijk in de cfclient).

## Starten

```bash
go run . -dji-token "<token>"                   # niet gewapend: verbinden, noodstoptest, landen
go run . -dji-token "<token>" -tello-arm        # opstijgen toegelaten, enkel in de vliegzone
```

Zet in een tweede terminal hetzelfde token in de omgeving en start de brug:

```powershell
$env:BRIDGE_TOKEN = "<token>"
python tools/crazyflie/bridge.py --uri radio://0/80/2M/E7E7E7E7E7
```

Zonder drone kun je de hele route repeteren met `--sim`. Bedien daarna [de Hardwaretafel](http://127.0.0.1:4175/hardware.html) of stuur `connect`, `test-kill`, `takeoff`, `rc`, `land` en `kill` naar `/api/hardware/pilot`.

## Hoe de brug de Crazyflie stuurt

De brug stuurt enkel lage-niveau hover-setpoints, 20 keer per seconde (`commander.send_hover_setpoint`). Ze gebruikt de high-level commander niet. Een Crazyflie die geen setpoints meer krijgt, zet de firmware na 0,5 s vlak en na 2 s motoren uit. Er is dus geen toestand waarin hij blijft zweven als de laptop of de radio wegvalt.

| Commando van de server | Crazyflie (te verifiëren op het toestel) |
|---|---|
| `command` | Is de radioverbinding open en komt er telemetrie? |
| `takeoff` | `platform.send_arming_request(True)` als de firmware dat kent. Daarna de hoogte in 2 s laten oplopen tot 0,5 m. |
| `rc lr fb ud yaw` | Hover-setpoint: vooruit en zijwaarts tot 0,5 m/s, draaien tot 90°/s, op/neer verandert de doelhoogte met maximaal 0,5 m/s en nooit boven 1,5 m. Een stick ouder dan 0,5 s telt als stilhangen. |
| `land` | Doelhoogte met 0,3 m/s naar 0, daarna `send_stop_setpoint`. |
| `emergency` | `send_stop_setpoint` en `loc.send_emergency_stop()`: motoren meteen uit. De firmware blijft daarna vergrendeld tot een herstart. |
| Telemetrie | `pm.vbat` (spanning, ruw omgerekend naar procent: 3,3 V leeg, 4,1 V vol) en `stateEstimate.z` (hoogte), 10 keer per seconde. |

**Spatie** in het venster van de brug is een lokale noodstop: motoren meteen uit, zonder omweg via de server. Daarna weigert de brug alles behalve een noodstop tot je hem herstart. Op de [Hardwaretafel](http://127.0.0.1:4175/hardware.html) is spatie ook de noodstop.

Valt de Go-server meer dan 2 s weg, dan landt de brug zelf en weigert ze nieuwe stuur- en opstijgcommando's. Ctrl+C landt eerst en stopt pas als de Crazyflie staat.

**Verbinding weg:** de hackathonregels vragen dat de drone landt als de verbinding wegvalt.

| Wat valt weg | Wat er gebeurt |
|---|---|
| De Go-server | De brug landt rustig. |
| De radio of de laptop | De firmware zet de motoren na 2 s uit, van maximaal 1,5 m hoog. Dat is geen zachte landing. |

Een zachte landing bij radioverlies vraagt code op de Crazyflie zelf (een app in de firmware). Die is er nog niet.

## Testen

```bash
python -m unittest discover tools/crazyflie
```

De end-to-end-test bouwt de Go-server, start hem met `-dji-token` en `-tello-arm` en vliegt een gesimuleerde Crazyflie: telemetrie, verbinden, noodstoptest, opstijgen, volle stick omhoog tot het plafond en de noodstop. Een tweede test stopt de server tijdens de vlucht en controleert dat de brug zelf landt. Met een plafond van 2 m faalt de test.

## Eerste vlucht

De brug laat pas opstijgen met een gedetecteerd Flow deck v2 en actuele hoogte- en batterijmetingen. Valt de meetstroom weg terwijl de radio nog werkt, dan begint de brug lokaal te landen en blijft opstijgen geblokkeerd tot na herstart en controle. Gebruik voor een onbekende locatie eerst de tafelproef en controleer de vrije vlieg- en landingszone, de vlakke vloer en het licht. De Flow deck meet beweging ten opzichte van de vloer. Beide sensoren zijn afhankelijk van de ondergrond en lichtomstandigheden. [Bitcraze · Getting started with the Flow deck](https://www.bitcraze.io/documentation/tutorials/getting-started-with-flow-deck/) · [Bitcraze · Firmwareparameters](https://www.bitcraze.io/documentation/repository/crazyflie-firmware/master/api/params/)

1. Batterij eruit terwijl je aan de drone werkt. Propellers en Flow deck controleren.
2. Server zonder `-tello-arm` starten. Verbinden en de noodstoptest doen op de grond. In de log van de brug moet `emergency: ok` staan.
3. Server opnieuw starten met `-tello-arm`, enkel in de afgebakende vliegzone, met iemand aan de spatiebalk of de noodstopknop.
4. Opstijgen, kort sturen en landen. Daarna de noodstop in de lucht testen, laag boven een zachte ondergrond.
5. Noteer firmware, cflib-versie, decks en wat je zag in het [testverslag](testverslag.md).
