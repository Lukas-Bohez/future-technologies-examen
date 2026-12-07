# DJI-brug (MSDK V5)

Een DJI Mini heeft geen open UDP-protocol zoals de Tello EDU. Enkel een Android-app met de DJI Mobile SDK V5 kan hem uitlezen en sturen. Die app draait op de telefoon aan de zender (bv. RC-N1). Ze praat over het lokale wifi-netwerk met de Go-server.

De server gebruikt voor de DJI dezelfde piloot als voor de Tello (`internal/tello`). Daardoor gelden dezelfde regels:

- opstijgen enkel met `-tello-arm`;
- eerst een noodstoptest op de grond die de app bevestigt;
- verse telemetrie, minstens 50% batterij en goed weer;
- piloot weg: na 1 s stilhangen, na 3 s landen;
- telemetrie weg: blind landen;
- sticks begrensd, met een hoogteplafond.

**Stand:**

| Onderdeel | Stand |
|---|---|
| Server-kant | Gebouwd en getest met een nep-app (`dji_bridge_test.go`). |
| Android-app | Niet nodig voor de hackathon: de examendrone is een Crazyflie 2.1 ([crazyflie.md](crazyflie.md)). Voor een DJI Mini staat de MSDK-koppeling nog open. De Go-referentie (`internal/djiapp`) oefent protocol, deadlines en lokale landing met een gesimuleerde Mini. |
| Proef met een echte Mini | Nog niet gebeurd. |

## Starten

```bash
go run . -dji-token "$(openssl rand -hex 16)"              # niet gewapend: verbinden, noodstop, landen
go run . -dji-token "<token>" -tello-arm -listen 0.0.0.0:4175   # opstijgen toegelaten, enkel in een proefzone
```

- Het token is een geheim. Zet het nooit in de repo; typ het in de app.
- De DJI-routes zijn met het token beveiligd.
- De bedieningsroute `/api/hardware/pilot` werkt enkel vanaf de servercomputer zelf.

## Protocol

Elke aanvraag van de app draagt de header `Authorization: Bearer <token>`.

| Methode en route | Body / antwoord | Wanneer |
|---|---|---|
| `POST /api/hardware/dji/telemetry` | `{"battery_percent": 74, "height_m": 1.2}` → `204` | Minstens 5 keer per seconde. Na 2 s stilte meldt de server **onbekend** en landt een vliegende drone. |
| `GET /api/hardware/dji/commands?wait_ms=10000` | `[{"seq": 7, "cmd": "takeoff", "need_ack": true, "deadline_unix_ms": 1796634002000}]` | Long polling levert opdrachten zodra ze klaarstaan. De deadline staat op opstijg- en stuurcommando's. |
| `POST /api/hardware/dji/ack` | `{"seq": 7, "reply": "ok"}` of `{"seq": 7, "reply": "error motorstop geweigerd"}` → `204`, of `410` als het commando al verlopen is | Na elk commando met `need_ack`. |

De uitvoeringsdeadline telt vanaf het inplannen op de server. Opstijgen verloopt na twee seconden en een stickstand na een halve seconde. De app vergelijkt `deadline_unix_ms` vlak voor uitvoering met de gesynchroniseerde systeemklok. Bij een verstreken of ontbrekende deadline wordt een opstijg- of stuurcommando overgeslagen. Als een antwoord nodig is, stuurt de app `error deadline verstreken`. Verbinding en actuele veiligheidsstatus worden ook vlak voor uitvoering gecontroleerd. Een landingsopdracht trekt nog wachtende opstijg- en stuurcommando's in. Een noodstop vervangt alle nog wachtende opdrachten en heeft zelf geen uitvoeringsdeadline.

De Go-referentie gebruikt korte polls. Valt de serververbinding langer dan twee seconden weg, dan vraagt de client rechtstreeks een landing aan zolang het toestel nog bereikbaar is. Nieuwe opstijg- en stuurcommando's blijven geweigerd nadat de verbinding terugkomt. De sessie kan na controle op de grond opnieuw gestart worden. Dit gedrag moet nog op Android en met de zender getest worden.

**Wachtrij:**

- Een noodstop gaat altijd vooraan en wist alles wat nog wachtte.
- Van `rc` telt enkel de laatste stickstand.
- Een commando dat niet op tijd bevestigd is, wordt geschrapt. De piloot behandelt dat als mislukt en landt bij twijfel.

## Commando's en hun DJI-tegenhanger

De app vertaalt de proefcommando's naar MSDK V5. De tabel gebruikt de openbare referentie. Bevestig de werking op het exacte toestel, de zender en firmware. [FlightControllerKey](https://developer.dji.com/api-reference-v5/Components/IKeyManager/Key_FlightController_FlightControllerKey.html) · [Virtual Stick](https://developer.dji.com/api-reference-v5/android-api/Components/IVirtualStickManager/IVirtualStickManager.html)

| Commando | Betekenis | MSDK V5 (te verifiëren) |
|---|---|---|
| `command` | Verbinden: is de drone gekoppeld? | `FlightControllerKey.KeyConnection` lezen. `ok` als die `true` is. |
| `takeoff` | Opstijgen. Pas `ok` als hij hangt. | `FlightControllerKey.KeyStartTakeoff` (`performAction`) |
| `land` | Gewoon landen | `FlightControllerKey.KeyStartAutoLanding` |
| `emergency` | Noodstopverzoek | Motorstop blijft onbevestigd voor de gekozen DJI Mini. Gebruik `KeyAreMotorsOn` als uitleesbare status bij de tafelproef. |
| `rc lr fb ud yaw` | Sticks, elk -100..100 | `VirtualStickManager` met het gedocumenteerde stickbereik ±660. [IStick](https://developer.dji.com/api-reference-v5/android-api/Components/IVirtualStickManager/IVirtualStickManager_DJIStick.html) |

De openbare FlightController-referentie documenteert de motorstatus en automatisch landen. Een werkende motorstop via de app vraagt modelgebonden bewijs. Geef in de app pas `ok` terug voor een grondtest als een geteste stopmogelijkheid en de gemeten motorstatus dat bevestigen. Een gestarte landing bevestigt alleen een landingsactie. [FlightControllerKey](https://developer.dji.com/api-reference-v5/Components/IKeyManager/Key_FlightController_FlightControllerKey.html)

## Repetitie zonder telefoon

`cmd/djiapp` speelt de Android-app met een gesimuleerde Mini. Het gebruikt dezelfde HTTP-route, deadlines en bevestigingen als de echte app. Het token komt uit de omgeving, zodat het niet in de shellgeschiedenis belandt.

```bash
export DJI_TOKEN=<minstens 16 tekens>
go run . -dji-token "$DJI_TOKEN" -tello-arm   # terminal 1: server
go run ./cmd/djiapp                           # terminal 2: gesimuleerde telefoon met Mini
```

Open daarna [de Hardwaretafel](http://127.0.0.1:4175/hardware.html), of stuur `connect`, `test-kill`, `takeoff`, `land` en `kill` naar `/api/hardware/pilot`. Het venster van `djiapp` toont elk uitgevoerd commando.

Er zijn twee varianten om te oefenen:

- Met `-refuse-motorstop` weigert de gesimuleerde Mini een motorstop in de lucht. De app landt dan en meldt dat.
- Stop `djiapp` met Ctrl+C tijdens een vlucht. Na 2 s meldt de server **onbekend** en zet hij een landing klaar.

`dji_app_e2e_test.go` test dezelfde route automatisch: van begin tot einde, en met een telefoon die het toestel even kwijt is.

Bij het overzetten naar Kotlin met MSDK V5 hoort elk deel van `internal/djiapp/app.go` bij een stuk van de app:

| Deel in Go | Waar het in de app thuishoort |
|---|---|
| `Execute` | De `when`-tak per commando |
| `Run` | De twee lussen |
| De `Aircraft`-interface | De MSDK-keys uit de tabel hierboven |

## Schets van de app-lus (Kotlin, niet gebouwd)

```kotlin
// Pseudocode: verbind met de server, stuur telemetrie, voer commando's uit.
while (running) {
    val cmds = http.get("$server/api/hardware/dji/commands?wait_ms=10000", token)
    for (c in cmds) {
        val isMovement = c.cmd == "takeoff" || c.cmd.startsWith("rc ")
        val reply = when {
            isMovement && (c.deadlineUnixMs == null ||
                System.currentTimeMillis() >= c.deadlineUnixMs) -> "error deadline verstreken"
            c.cmd == "command"   -> if (isConnected()) "ok" else "error niet gekoppeld"
            c.cmd == "takeoff"   -> perform(KeyStartTakeoff)
            c.cmd == "land"      -> perform(KeyStartAutoLanding)
            c.cmd == "emergency" -> requestVerifiedStopOrReportUnavailable()
            c.cmd.startsWith("rc ") -> { setVirtualSticks(c.cmd); null }
            else -> "error onbekend"
        }
        if (c.needAck && reply != null) http.post("$server/api/hardware/dji/ack", Ack(c.seq, reply), token)
    }
}
// Aparte lus, 5 Hz: batterij (BatteryKey) en hoogte (FlightControllerKey) naar /telemetry.
```

## Welke drones

Zie de tabel in [hardware.md](hardware.md). Ondersteund door MSDK V5: Mini 3, Mini 3 Pro en Mini 4 Pro, met een ondersteunde zender en firmware. De Mini 4K en de Mini 2 SE staan niet op de lijst; voor die modellen blijft het bij de simulatie.
