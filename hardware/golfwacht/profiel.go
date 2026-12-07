package golfwacht

import "strconv"

// Profiel beschrijft een drone waarop de golfwacht-module kan meevliegen.
// Elk cijfer komt letterlijk van de specificatiepagina van de fabrikant (Bron).
// Velden die de fabrikant niet vermeldt, staan in Afgeleid: daar nemen we de
// strengste waarde van de DJI-profielen ("bij twijfel strenger").
type Profiel struct {
	Sleutel string // kort, voor het seriële protocol
	Naam    string
	// Opstijggewicht zoals vermeld. "< 249 g" bewaren we als bovengrens 249.
	MassaG float64
	// Grootste kanteling die het toestel zelf maakt, in de sportiefste modus.
	MaxKantelingGr float64
	// Werktemperatuur van het toestel (niet van de afstandsbediening).
	MinTempC, MaxTempC float64
	MaxWindMps         float64
	// Bereik van de neerwaartse sensor. Lager dan OnderMinM ziet het toestel
	// de grond of het water niet meer betrouwbaar.
	OnderMinM, OnderMaxM float64
	MaxDalingMps         float64
	// Hoe een externe module het toestel echt kan laten landen.
	Koppeling string
	Bron      string
	Afgeleid  []string
}

// C0GrensG is de massagrens van klasse C0 (EU 2019/945): minder dan 250 g.
const C0GrensG = 250.0

const dji = "Geen open ingang op de vluchtcontroller: de module waarschuwt, de piloot landt."

// Profielen bevat de drones waarmee de module rekening houdt. Bronnen gelezen
// op 7 december 2026.
var Profielen = []Profiel{
	{
		Sleutel: "mini2", Naam: "DJI Mini 2",
		MassaG: 249, MaxKantelingGr: 40, MinTempC: 0, MaxTempC: 40,
		MaxWindMps: 8.5, OnderMinM: 0.5, OnderMaxM: 10, MaxDalingMps: 3.5,
		Koppeling: dji,
		Bron:      "https://www.dji.com/support/product/mini-2",
	},
	{
		Sleutel: "mini3", Naam: "DJI Mini 3",
		MassaG: 248, MaxKantelingGr: 40, MinTempC: -10, MaxTempC: 40,
		MaxWindMps: 10.7, OnderMinM: 0.5, OnderMaxM: 10, MaxDalingMps: 3.5,
		Koppeling: dji,
		Bron:      "https://www.dji.com/mini-3/specs",
	},
	{
		Sleutel: "mini4pro", Naam: "DJI Mini 4 Pro",
		MassaG: 249, MaxKantelingGr: 35, MinTempC: -10, MaxTempC: 40,
		MaxWindMps: 10.7, OnderMinM: 0.3, OnderMaxM: 12, MaxDalingMps: 5,
		Koppeling: dji,
		Bron:      "https://www.dji.com/mini-4-pro/specs",
	},
	{
		Sleutel: "telloedu", Naam: "Ryze Tello EDU",
		MassaG: 87,
		// Niet vermeld door Ryze: strengste waarden van de DJI-profielen.
		MaxKantelingGr: 35, MinTempC: 0, MaxTempC: 40, MaxWindMps: 8.5,
		OnderMinM: 0.5, OnderMaxM: 10, MaxDalingMps: 3.5,
		Koppeling: "Tello SDK via wifi (UDP 8889): 'land' of 'emergency'.",
		Bron:      "https://www.ryzerobotics.com/tello-edu/specs",
		Afgeleid:  []string{"kanteling", "temperatuur", "wind", "neerwaartse sensor", "daalsnelheid"},
	},
}

// ZoekProfiel geeft het profiel met deze sleutel, of -1.
func ZoekProfiel(sleutel string) int {
	for i, p := range Profielen {
		if p.Sleutel == sleutel {
			return i
		}
	}
	return -1
}

// Compatibiliteit is het oordeel over één drone met de module erop.
type Compatibiliteit struct {
	Profiel  Profiel
	TotaalG  float64
	MargeG   float64 // ruimte tot de C0-grens; negatief = erover
	BlijftC0 bool
	Gewogen  bool
	Punten   []string
}

// Controleer beoordeelt of de module op dit toestel past. moduleG is de
// gewogen massa van module, batterij en bevestiging; 0 betekent nog niet gewogen.
func Controleer(p Profiel, moduleG float64) Compatibiliteit {
	c := Compatibiliteit{Profiel: p, TotaalG: p.MassaG + moduleG, Gewogen: moduleG > 0}
	c.MargeG = C0GrensG - c.TotaalG
	c.BlijftC0 = c.TotaalG < C0GrensG
	if !c.Gewogen {
		c.Punten = append(c.Punten, "Weeg de module met batterij en bevestiging: de C0-marge is "+getal(C0GrensG-p.MassaG, 0)+" g.")
	} else if !c.BlijftC0 {
		c.Punten = append(c.Punten, "Samen "+getal(c.TotaalG, 0)+" g: geen C0 meer (EU 2019/945), dus registratie en A1/A3-regels.")
	}
	c.Punten = append(c.Punten,
		"Neerwaartse sensor meet van "+getal(p.OnderMinM, 1)+" tot "+getal(p.OnderMaxM, 0)+" m: lager is het toestel blind voor de golven.",
		"Kantelalarm boven "+getal(p.MaxKantelingGr+KantelMargeGr, 0)+" graden, temperatuur "+getal(p.MinTempC, 0)+" tot "+getal(p.MaxTempC, 0)+" °C.",
		p.Koppeling)
	if len(p.Afgeleid) > 0 {
		s := "Niet vermeld door de fabrikant, dus strengste DJI-waarde:"
		for i, a := range p.Afgeleid {
			if i > 0 {
				s += ","
			}
			s += " " + a
		}
		c.Punten = append(c.Punten, s+".")
	}
	return c
}

func getal(v float64, decimalen int) string {
	return strconv.FormatFloat(v, 'f', decimalen, 64)
}
