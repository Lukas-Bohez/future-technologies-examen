# Testverslag

| Proef | Opstelling | Vastgesteld |
|---|---|---|
| Golfalarm | Publieke Babylon-demo, 1.000 toestellen | Na vasthouden van de daalknop verscheen het golfalarm en toonde de meter 1,2 m vrije ruimte. |
| Hogere tegel naast de romp | JavaScript-test die de drone op een tegelrand zet | De hoogtebeveiliging rekende met de hoogste tegel onder het toestel. |
| Noodstop en meekijker | Twee lokale HTTP-clients tegen de Go-server | Een achterlopende client kon de oefening stoppen. Een reset van vóór de noodstop werd geweigerd. Daarna lukte een reset met de actuele toestand. |
| Pilootverbinding weg | Lokale Go-server. De piloot vloog 7 m van het dek weg. Daarna 11 seconden zonder aanvragen. | Bij de volgende aanvraag meldde de server een landing op het dek met als oorzaak verbindingsverlies. |
| Wind, regen, batterij en verdwenen drone | Go-tests met gesimuleerde storingen | De piloot verloor de besturing. De drone ging terug naar het dek of kreeg bij verloren telemetrie de status onbekend. |
| Tello State | Synthetische pakketten via UDP naar de Go-server | Batterij en hoogte verschenen in de HTTP-route. Na signaalverlies verdwenen beide velden. Een nieuw geldig pakket herstelde de uitlezing. |
| Hardwaretafel | Go-server met `-bench-mock` en de JavaScript-bediening tegen de echte lokale API | De pagina toonde de oefenstand en 74% batterij. Verbinden maakte de grondtest beschikbaar. De stop vergrendelde de sessie en gaf motorstatus onbekend terug. |
| Tello-piloot | Go-tests met een nep-Tello over UDP op loopback | Zonder bevestigde noodstoptest of zonder `-tello-arm` bereikte geen `takeoff` de drone. Na de noodstop bleven opstijgen en sturen geweigerd. Zonder piloot hing de drone na 1 s stil en landde hij na 3 s. Zonder telemetrie bleef de server `land` sturen. Bij 20% batterij landde hij. Sticks werden begrensd tot 30 en boven 1,5 m kwam er geen stijgcommando meer door. Op 1,9 m stuurde de server `rc 0 0 -15 0`, ook toen de piloot stijgen vroeg. |
| DJI-route | `cmd/djiapp` en `dji_app_e2e_test.go`: gesimuleerde telefoon met Mini tegen de echte server over HTTP | Verbinden, noodstoptest en opstijgen kwamen in volgorde aan. De noodstop bereikte de Mini. Toen de telefoon het toestel kwijt was, meldde de server na 2 s **onbekend**. Na het herstel landde de Mini. Een verlopen opstijg- of stickcommando werd overgeslagen. Een geweigerde motorstop leidde tot een landing. |
| DJI-route met twee processen | Server met `-dji-token` en `cmd/djiapp` als aparte programma's | De app voerde `command`, `emergency` (grondtest), `takeoff` en `land` uit en bevestigde elk commando. |
| Zwermkern met 1.000 drones | `npm test` op `src/sim` | Na **iedereen landen** stonden alle 1.000 drones op hun platform, met 0 botsingen, 0 in zee en 0 s laag boven mensen. Bij een monstergolf bleef elke drone meer dan 1 m boven het water. |
| Publieke demo | GitHub Pages, 1.000 toestellen, daalknop ingedrukt | De drone daalde van 4,4 m naar 1,2 m. Daar verscheen **Golf dichtbij · hoogtebeveiliging** en zakte hij niet verder. De zoektocht naar `/api/sea` gaf een verwachte 404, omdat Pages geen Go-server heeft. |
| Fotoredding in één wereld | GitHub Pages, 1.000 toestellen, opgenomen met `tools/record-demo.mjs` | Een foto vanop 18 m boven de gewonde op het strand gaf **Te hoog**. Met de daalknop ingedrukt bleef de drone 3 m boven het hoofd hangen (**Persoon onder je · afstand houden**). De foto daar gaf **gered 1/9**. De wandelaar in het bos gaf **gered 2/9**. Na een regenbui vloog de drone vanuit het bos terug naar het dek. [Video](getij-demo.webm) |
| Crazyflie-brug | `tools/crazyflie/test_bridge.py`: de echte Go-server met `-dji-token` en `-tello-arm`, de brug met een gesimuleerde Crazyflie | Telemetrie, verbinden, noodstoptest en opstijgen kwamen in volgorde aan. Volle stick omhoog werd `rc 0 0 30 0` en de Crazyflie bleef onder 1,7 m (met een plafond van 2 m faalt de test). De noodstop zette de motoren uit. Toen de server tijdens de vlucht stopte, landde de brug zelf. Spatie in de brug gaf een lokale noodstop die daarna opstijgen weigerde. |
| Spatie op de Hardwaretafel | Go-server met `-bench-mock`, headless Chrome, focus op **Verbind** | Spatie gaf **Noodstop vergrendeld** en drukte de knop met focus niet in. |

**Gevonden en opgelost tijdens het testen:**

- **Botsingen bij het landen.** Met 1.000 drones botsten er eerst 7 tot 11 bij het landen. Elke drone landt nu op zijn eigen plek en wacht met stijgen of zakken als er iemand door zijn kolom vliegt.
- **De mast.** Een drone vloog door de dunne mast van de zeilboot, omdat de controle die tussen twee metingen oversloeg. Obstakels worden nu langs de hele baan gecontroleerd.
- **Wachtende DJI-aanvragen.** Een DJI-aanvraag bleef 10 s wachten nadat de telefoon had opgehangen. Ze stopt nu meteen en de commando's blijven in de wachtrij.
- **Lege pagina's via Go op Windows.** Op een Windows-laptop bleven de zee, de kaart en de Hardwaretafel leeg zolang Go ze serveerde. Het Windows-register gaf `.mjs` als `text/plain` door, en de browser weigerde de modules. De types liggen nu vast in `mime_types.go`, met een test. Daarna werkte de Hardwaretafel met de DJI-brug en de gesimuleerde telefoon: verbinden, grondtest en noodstop kwamen aan.
- **De hackathonregels.** De examendrone is een Crazyflie 2.1, met maximaal 1,5 m hoogte en een noodstoptoets in elk script. Onze piloot liet tot 2 m toe en de Hardwaretafel had geen noodstoptoets. Nu: plafond 1,5 m, spatie als noodstop, en een Crazyflie-brug.
- **Server weg tijdens een DJI-vlucht.** Het herstarten van de server leverde een echte proef op: de referentie-app vergrendelde de besturing na 2 s en landde zelf.

De eerste vlucht op een fysiek toestel, de modelgebonden overname via de zender en een klasproef met twee fysieke laptops wachten op apparatuur en locatie. Noteer voor de tafelproef toestel, zender, firmware en gemeten status. [Opstelling en compatibiliteit](hardware.md)
