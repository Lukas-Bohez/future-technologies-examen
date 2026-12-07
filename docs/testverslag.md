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

De eerste vlucht op een fysiek toestel, de modelgebonden overname via de zender en een klasproef met twee fysieke laptops wachten op apparatuur en locatie. Noteer voor de tafelproef toestel, zender, firmware en gemeten status. [Opstelling en compatibiliteit](hardware.md)
