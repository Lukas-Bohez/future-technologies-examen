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
| Android-app | Bestaat nog niet. Hieronder staan het protocol en een schets. |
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
| `GET /api/hardware/dji/commands?wait_ms=10000` | `[{"seq": 7, "cmd": "takeoff", "need_ack": true}]` | Long polling: een noodstop komt meteen binnen. Daarna onmiddellijk opnieuw vragen. |
| `POST /api/hardware/dji/ack` | `{"seq": 7, "reply": "ok"}` of `{"seq": 7, "reply": "error motorstop geweigerd"}` → `204`, of `410` als het commando al verlopen is | Na elk commando met `need_ack`. |

De brug laat een opstijgaanvraag maximaal twee seconden in de wachtrij staan. Een stickstand verloopt na een halve seconde. Een landingsopdracht trekt nog wachtende opstijg- en stuurcommando's in. Een noodstop vervangt alle nog wachtende opdrachten. De app kan een al opgehaalde opdracht intussen nog bezitten. Controleer daarom in de app vlak voor uitvoering de actuele verbinding en veiligheidsstatus.

**Wachtrij:**

- Een noodstop gaat altijd vooraan en wist alles wat nog wachtte.
- Van `rc` telt enkel de laatste stickstand.
- Een commando dat niet op tijd bevestigd is, wordt geschrapt. De piloot behandelt dat als mislukt en landt bij twijfel.

## Commando's en hun DJI-tegenhanger

Dezelfde tekstcommando's als de Tello SDK 2.0. In de app vertaal je ze naar MSDK V5. Controleer elke key in de [MSDK V5 API-referentie](https://developer.dji.com/api-reference-v5/android-api/Components/IKeyManager/IKeyManager.html) voor jouw SDK-versie: de namen hieronder zijn een vertrekpunt, niet getest.

| Commando | Betekenis | MSDK V5 (te verifiëren) |
|---|---|---|
| `command` | Verbinden: is de drone gekoppeld? | `FlightControllerKey.KeyConnection` lezen. `ok` als die `true` is. |
| `takeoff` | Opstijgen. Pas `ok` als hij hangt. | `FlightControllerKey.KeyStartTakeoff` (`performAction`) |
| `land` | Gewoon landen | `FlightControllerKey.KeyStartAutoLanding` |
| `emergency` | Motoren onmiddellijk uit | Motorstop (`KeyStopMotors` of gelijkaardig). Zie de waarschuwing hieronder. |
| `rc lr fb ud yaw` | Sticks, elk -100..100 | `VirtualStickManager`: schaal naar het stickbereik van de SDK (±660 volgens de documentatie, controleren). |

> **Waarschuwing over de noodstop.** DJI laat een motorstop in de lucht vaak enkel toe met een stickcombinatie of een instelling in de firmware. Weigert de drone, antwoord dan `error ...`. Stuur zelf meteen `KeyStartAutoLanding` en meld dat in het ack-antwoord. De piloot logt dat de motorstatus onbevestigd is. De fysieke zender blijft altijd de eerste noodstop: houd hem in de hand.

## Schets van de app-lus (Kotlin, niet gebouwd)

```kotlin
// Pseudocode: verbind met de server, stuur telemetrie, voer commando's uit.
while (running) {
    val cmds = http.get("$server/api/hardware/dji/commands?wait_ms=10000", token)
    for (c in cmds) {
        val reply = when {
            c.cmd == "command"   -> if (isConnected()) "ok" else "error niet gekoppeld"
            c.cmd == "takeoff"   -> perform(KeyStartTakeoff)
            c.cmd == "land"      -> perform(KeyStartAutoLanding)
            c.cmd == "emergency" -> stopMotorsOrLand()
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
