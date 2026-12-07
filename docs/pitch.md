# Getij · pitch met live demo

**0:00–0:35 · Vraag aan de klas**

Stel dat je met een kleine drone boven zee vliegt. De hoogtemeter blijft op drie meter staan. Is dat veilig? Kijk eens naar het water. Het referentiepunt van je hoogtemeter staat stil, maar die golf komt omhoog. Op het moment dat je het verschil ziet, moet je ook nog reageren. Voor studenten en bezoekers van een roboticalabo wilden we dat probleem voelbaar maken. Daarom geef ik de besturing even aan iemand anders.

**0:35–1:20 · Laat iemand vliegen**

Klik op Start vlucht. De oranje drone is van jou. Vlieg met Z of S eens dwars over de golfkammen. Houd nu A ingedrukt, ook als het lampje knippert. Kijk linksboven naar de afstand. Je blijft vragen om te dalen, maar de beweging verandert zodra de marge te klein wordt. Laat A los en druk op E. Je ziet tegelijk wat je als piloot vraagt en wat de beveiliging toestaat. Dat onderscheid kunnen we hier opnieuw demonstreren zonder een toestel nat te maken. Vlieg dan naar het strand: bij het rode baken wacht een gewonde. Druk F voor een foto. Te hoog is onherkenbaar, en lager dan drie meter boven een hoofd laat de beveiliging niet toe.

**1:20–2:10 · Toon de techniek**

Start een nieuwe oefening en kies duizend toestellen. Eén bestuur je zelf. De andere volgen geprogrammeerde bewegingen boven hetzelfde golfveld. In Babylon.js gebruiken de zeetegels en de zwerm herhaalde exemplaren van dezelfde geometrie. Voor elke positie geeft een functie de hoogte van de bijbehorende watertegel. De besturing vergelijkt die hoogte met de gevraagde vlieghoogte. Dezelfde functie tekent het water. Daardoor correspondeert de waarschuwing met de golf die je ziet. De test houdt de daalknop 2.400 tijdstappen ingedrukt, ook tijdens het vliegen over tegelranden.

**2:10–3:00 · Laat de grens en de noodstop zien**

Kies **Regenbui** en activeer de storing. De piloot geeft de besturing af en de drone keert terug naar het dek. Druk dan op spatie om te tonen dat de noodstop de oefening bevriest. Voor echte hardware testen we eerst de meetketen op tafel. In onze repetitie valt het Tello-signaal weg en toont Go na twee seconden **onbekend**. Bij een echte vlucht moeten we ook rekening houden met sensorvertraging, een begrensde stijgsnelheid en de overname via de zender. Welke van die drie zouden jullie als eerste testen?
