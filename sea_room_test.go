package main

import (
	"math"
	"strings"
	"testing"
	"time"
)

// De hoogste golf volgt uit de sinussen: 1,6 + 0,65, afgerond op 0,2. Hij wordt
// ook echt bereikt, anders waarschuwt de golfzone voor niets.
func TestHoogsteGolf(t *testing.T) {
	hoogste := -10.0
	for x := -24.0; x <= 24; x += 2 {
		for z := -24.0; z <= 24; z += 2 {
			for tt := 0.0; tt < 120; tt += .05 {
				hoogste = max(hoogste, (seaWeather{}).wave(x, z, tt))
			}
		}
	}
	if math.Abs(hoogste-seaMaxKam) > 1e-9 {
		t.Fatalf("hoogste golf %v, constante %v", hoogste, seaMaxKam)
	}
}

func TestVoorspellingZiertDeVolgendeTop(t *testing.T) {
	now := time.Now()
	s := newSea(now)
	if !s.apply(seaCommand{Action: "start", Client: "piloot01"}, now) {
		t.Fatal("opstijgen")
	}
	for i := 0; i < 200; i++ {
		now = now.Add(50 * time.Millisecond)
		s.apply(seaCommand{Action: "input", Client: "piloot01", Y: -1}, now)
		s.advance(now)
		f := s.frame("piloot01", now)
		if f.Mode != "vlucht" {
			t.Fatalf("modus %s", f.Mode)
		}
		if f.Voorspeld > f.Gap+1e-9 || f.TotKam < 0 || f.TotKam > seaVooruit {
			t.Fatalf("voorspelling %+v", f.seaPose)
		}
		// Wat voorspeld werd, klopt met de golven zelf op dat moment.
		if want := f.Y - seaFloor(f.X, f.Y, f.Z, f.T+f.TotKam, f.Pitch, f.Roll, s.people, s.weather); math.Abs(want-f.Voorspeld) > 1e-9 {
			t.Fatalf("voorspeld %v, golven zeggen %v", f.Voorspeld, want)
		}
		if f.Kam > f.Voorspeld+1e-9 {
			t.Fatalf("de hoogst mogelijke golf ligt nooit lager dan een voorspelde: %+v", f.seaPose)
		}
	}
	// Meekijkers zien de voorspelling van elke piloot.
	if f := s.frame("meekijker", now); len(f.Peers) != 1 || f.Peers[0].Voorspeld == 0 {
		t.Fatalf("peers %+v", f.Peers)
	}
}

// Een vergrendelde zee moet op elk scherm zeggen waarom.
func TestNoodstopReden(t *testing.T) {
	now := time.Now()
	s := newSea(now)
	stop := func(reden string) bool {
		return s.apply(seaCommand{Action: "stop", Client: "golfwacht-module", Reden: reden}, now)
	}
	reden := func() string { return s.frame("meekijker", now).Reden }
	if !stop("golfwacht-module: te schuin") || reden() != "golfwacht-module: te schuin" {
		t.Fatalf("reden %q", reden())
	}
	if !stop("tweede scherm") || reden() != "golfwacht-module: te schuin" {
		t.Fatal("een latere stop mag de eerste oorzaak niet overschrijven")
	}
	if !s.apply(seaCommand{Action: "reset", Client: "meekijker", N: 64, Revision: s.revision}, now) || reden() != "" {
		t.Fatal("nieuwe oefening wist de reden")
	}
	if !stop("") || !strings.Contains(reden(), "scherm") {
		t.Fatalf("browserstop zonder reden: %q", reden())
	}
	s.apply(seaCommand{Action: "reset", Client: "meekijker", N: 64, Revision: s.revision}, now)
	if !stop("a\x00b\nc"+strings.Repeat("x", 200)) || reden() != "abc"+strings.Repeat("x", 77) {
		t.Fatalf("niet opgekuist: %q", reden())
	}
}

func TestGedeeldeZee(t *testing.T) {
	now := time.Now()
	s := newSea(now)
	send := func(action, client string, rev uint64) bool {
		return s.apply(seaCommand{Action: action, Client: client, N: 1000, Revision: rev}, now)
	}
	if !send("stop", "meekijker", 0) || send("start", "piloot01", 0) {
		t.Fatal("noodstop voor vertrek")
	}
	if send("start", "piloot01", 1) || !send("reset", "meekijker", 1) ||
		send("start", "piloot01", 1) || !send("start", "piloot01", 2) {
		t.Fatal("generatiecontrole")
	}
	if s.n != 1000 || send("input", "meekijker", 2) {
		t.Fatal("zwerm of pilootrol")
	}
	for i := 0; i < 800; i++ {
		s.apply(seaCommand{Action: "input", Client: "piloot01", X: 1, Y: -1, Revision: 2}, now)
		now = now.Add(50 * time.Millisecond)
		s.advance(now)
		if s.pilots["piloot01"].Gap < 1.2-1e-8 {
			t.Fatal("water geraakt")
		}
	}
	if !s.pilots["piloot01"].Warning {
		t.Fatal("alarm ontbreekt")
	}
	now = now.Add(3 * time.Second)
	s.advance(now)
	if s.pilots["piloot01"].Mode != "terugkeer" || s.pilots["piloot01"].Fault != "verbinding" || send("input", "piloot01", 2) {
		t.Fatal("verloren verbinding")
	}
	if !send("stop", "meekijker", 2) || !s.stopped {
		t.Fatal("noodstop vanaf tweede scherm")
	}
}

func TestZeeLandtZonderStuurberichten(t *testing.T) {
	now := time.Now()
	s := newSea(now)
	pilot := seaCommand{Action: "start", Client: "piloot01"}
	if !s.apply(pilot, now) {
		t.Fatal("start geweigerd")
	}
	s.pilots["piloot01"].X, s.pilots["piloot01"].Z = 16, -12
	pilot.Action, pilot.X = "input", 1
	if !s.apply(pilot, now) {
		t.Fatal("invoer geweigerd")
	}
	now = now.Add(2 * time.Second)
	s.advance(now)
	if s.pilots["piloot01"].Mode != "terugkeer" || s.pilots["piloot01"].Fault != "verbinding" || s.pilots["piloot01"].X >= 16 || s.apply(pilot, now) {
		t.Fatalf("verbinding weg zonder afgebroken besturing: %+v", s.pilots["piloot01"])
	}
	for range 500 {
		now = now.Add(50 * time.Millisecond)
		s.advance(now)
	}
	if s.pilots["piloot01"].Mode != "geland" || s.pilots["piloot01"].X != 0 || s.pilots["piloot01"].Z != 0 || s.apply(pilot, now) {
		t.Fatalf("landing na verbindingsverlies niet afgerond: %+v", s.pilots["piloot01"])
	}
}

func TestZeeAfbrekenBijStoring(t *testing.T) {
	for _, fault := range []string{"wind", "regen", "batterij", "telemetrie"} {
		t.Run(fault, func(t *testing.T) {
			now := time.Now()
			s := newSea(now)
			pilot := seaCommand{Action: "start", Client: "piloot01"}
			if !s.apply(pilot, now) {
				t.Fatal("start geweigerd")
			}
			s.pilots["piloot01"].X, s.pilots["piloot01"].Z = 16, -12
			if !s.apply(seaCommand{Action: "fault", Client: "piloot01", Fault: fault}, now) {
				t.Fatal("storing geweigerd")
			}
			pilot.Action = "input"
			if s.apply(pilot, now) {
				t.Fatal("handmatige sturing na storing")
			}
			for range 500 {
				now = now.Add(50 * time.Millisecond)
				s.advance(now)
			}
			if fault == "telemetrie" {
				if s.pilots["piloot01"].Mode != "onbekend" {
					t.Fatal("uitkomst vermiste drone moet onbekend blijven")
				}
			} else if s.pilots["piloot01"].Mode != "geland" || s.pilots["piloot01"].X != 0 || s.pilots["piloot01"].Z != 0 {
				t.Fatalf("terugkeer niet afgerond: %+v", s.pilots["piloot01"])
			}
		})
	}
}

func TestZeeTerugkeerOntwijktObstakelsZonderHandmatigeInvoer(t *testing.T) {
	for _, start := range []seaPose{{X: .3, Y: 7, Z: 66}, {X: -35, Y: 7, Z: 47}} {
		pilot := seaPilot{seaPlayer: seaPlayer{seaPose: start}, input: seaCommand{X: 1, Y: -1, Z: 1, Yaw: -1}}
		pilot.Mode = "terugkeer"
		climbed := false
		for i := 0; i < 2400 && pilot.Mode != "geland"; i++ {
			pilot.advance(.05, float64(i)*.05, nil, seaWeather{})
			if seaCoast.blocked(pilot.X, pilot.Y, pilot.Z) || pilot.Pitch != 0 || pilot.Roll != 0 {
				t.Fatalf("terugkeer volgt geen veilige route: %+v", pilot.seaPose)
			}
			climbed = climbed || pilot.Y > start.Y+1
		}
		if pilot.Mode != "geland" || pilot.X != 0 || pilot.Z != 0 || climbed != (start.X < 0) {
			t.Fatalf("onverwachte terugkeer vanaf %+v: %+v", start, pilot.seaPose)
		}
	}
}
func TestGedeeldeZeeStuurtVolgensDeNeusrichting(t *testing.T) {
	now := time.Now()
	s := newSea(now)
	command := seaCommand{Action: "start", Client: "piloot01"}
	if !s.apply(command, now) {
		t.Fatal("start geweigerd")
	}
	command.Action, command.Yaw = "input", 1
	if !s.apply(command, now) {
		t.Fatal("draaien geweigerd")
	}
	for range 20 {
		now = now.Add(50 * time.Millisecond)
		s.advance(now)
	}
	command.Yaw, command.Z = 0, .5
	if !s.apply(command, now) {
		t.Fatal("fijne pitch geweigerd")
	}
	now = now.Add(50 * time.Millisecond)
	s.advance(now)
	if f := s.pilots["piloot01"]; f.Yaw < 1.5 || f.Pitch <= 0 || f.Pitch >= .175 || f.X <= 0 || f.Z >= f.X {
		t.Fatalf("pitch stuurt niet mee met de neus: %+v", f)
	}
	speed, pitch := s.pilots["piloot01"].vx, s.pilots["piloot01"].Pitch
	command.Z = 0
	s.apply(command, now)
	s.advance(now.Add(50 * time.Millisecond))
	if s.pilots["piloot01"].vx <= 0 || s.pilots["piloot01"].vx >= speed || s.pilots["piloot01"].Pitch <= 0 || s.pilots["piloot01"].Pitch >= pitch {
		t.Fatal("de drone moet afvlakken en geleidelijk afremmen")
	}
}

func TestUitvalVanEenPilootLaatDeAndereDoorvliegen(t *testing.T) {
	now := time.Now()
	s := newSea(now)
	for _, id := range []string{"piloot01", "piloot02"} {
		if !s.apply(seaCommand{Action: "start", Client: id}, now) {
			t.Fatal("opstijgen geweigerd voor", id)
		}
	}
	for range 60 {
		now = now.Add(50 * time.Millisecond)
		if !s.apply(seaCommand{Action: "input", Client: "piloot02", X: 1}, now) {
			t.Fatal("tweede piloot verloor de besturing")
		}
		s.advance(now)
	}
	a, b := s.pilots["piloot01"], s.pilots["piloot02"]
	if a.Fault != "verbinding" || b.Mode != "vlucht" || b.X <= b.HomeX {
		t.Fatalf("onafhankelijke besturing na uitval: %v, %v", a.Mode, b.Mode)
	}
}

func TestZeeWaarschuwtVoordatDeDroneWordtBegrensd(t *testing.T) {
	pilot := seaPilot{seaPlayer: seaPlayer{seaPose: seaPose{Mode: "vlucht", X: 0, Y: 7.5, Z: 65}}, vy: -2}
	pilot.advance(0, 0, seaCoast.People, seaWeather{})
	if pilot.AlertIn <= 0 || pilot.AlertIn > 1.5 || pilot.Warning || pilot.Intervening || pilot.Y != 7.5 {
		t.Fatalf("vroegtijdige waarschuwing ontbreekt: %+v", pilot.seaPose)
	}
	pilot.input.Y = -1
	for i := 0; i < 100; i++ {
		pilot.advance(1.0/60, float64(i)/60, seaCoast.People, seaWeather{})
	}
	if !pilot.Intervening {
		t.Fatal("hoogtebeveiliging grijpt niet in")
	}
}

func TestReddingsmissieLooptDoor(t *testing.T) {
	now := time.Now()
	s := newSea(now)
	s.rescued = len(s.people)
	for _, target := range s.people {
		s.found[target.ID] = true
	}
	first := s.people[0]
	s.next = .25
	s.advance(now.Add(300 * time.Millisecond))
	if s.round != 2 || s.people[0] == first || len(s.found) != 0 || s.rescued != len(s.people) {
		t.Fatalf("nieuwe oproep ontbreekt: ronde %d, gered %d", s.round, s.rescued)
	}
}

func TestBosringEnVlieghulp(t *testing.T) {
	ring := seaCoast.Rings[0]
	p := seaPilot{seaPlayer: seaPlayer{seaPose: seaPose{Mode: "vlucht", X: ring.X, Y: ring.Y, Z: ring.Z - .1}}, vz: 4}
	p.advance(.05, 0, seaCoast.People, seaWeather{})
	if p.Ring != 1 || !p.Assisted {
		t.Fatalf("ringpassage of assistentie ontbreekt: %+v", p.seaPlayer)
	}
}

func TestGedeeldeGrotEnZendergrens(t *testing.T) {
	p := seaPilot{seaPlayer: seaPlayer{seaPose: seaPose{Mode: "vlucht", X: 0, Y: 6.7, Z: 60.5}, Ring: 2, Course: 1, Pattern: 1}}
	p.input.Z = 1
	for i := 0; i < 150; i++ {
		p.advance(.02, float64(i)*.02, seaCoast.People, seaWeather{})
		if seaCoast.blocked(p.X, p.Y, p.Z) || p.Y >= 9 {
			t.Fatalf("grot onbruikbaar: %+v", p.seaPose)
		}
	}
	if p.Z <= 71 || p.Ring < 4 {
		t.Fatalf("grot niet doorgevlogen: %+v", p.seaPlayer)
	}
	x, z, limited := seaCoast.limitFlight(80, 90)
	if !limited || math.Hypot(x-seaCoast.Radio.X, z-seaCoast.Radio.Z) > seaCoast.Radio.Range+1e-8 {
		t.Fatal("zendergrens ontbreekt")
	}
}

func TestGedeeldeZeeRemtVoorEenAnderePiloot(t *testing.T) {
	now := time.Now()
	room := newSea(now)
	if !room.takeoff("piloot01", now) || !room.takeoff("piloot02", now) {
		t.Fatal("opstijgen geweigerd")
	}
	a, b := room.pilots["piloot01"], room.pilots["piloot02"]
	a.Y, b.Y, b.Z = 10, 10, 1.8
	a.input.Z = 1
	for i := 1; i < 13; i++ {
		room.advance(now.Add(time.Duration(i) * 50 * time.Millisecond))
	}
	if !a.TrafficLimit || b.Z-a.Z < 1.7 {
		t.Fatalf("afstandsbewaking ontbreekt: %v tegenover %v", a.seaPose, b.seaPose)
	}
}

func TestZoektochtMetVerkenner(t *testing.T) {
	now := time.Now()
	room := newSea(now)
	pilot := seaCommand{Action: "start", Client: "piloot01"}
	if !room.apply(pilot, now) {
		t.Fatal("start geweigerd")
	}
	pilot.Action = "search"
	if !room.apply(pilot, now) || room.apply(pilot, now) {
		t.Fatal("zoektocht kan niet starten of wordt dubbel gestart")
	}
	chosen := room.search.Site
	room.search.advance(15, false)
	if f := room.frame("meekijker", now); f.Search == nil || f.Search.Hint != chosen {
		t.Fatalf("sectormelding ontbreekt: %+v", f.Search)
	}
	pilot.Action = "bottle"
	p := room.pilots[pilot.Client]
	p.Yaw = math.Pi
	if room.apply(pilot, now) {
		t.Fatal("fles achter de camera telt mee")
	}
	p.X, p.Y, p.Z, p.Yaw = room.search.X, room.search.Y+4, room.search.Z-6, 0
	if !room.apply(pilot, now) || !room.search.Found {
		t.Fatal("geldige foto telt niet mee")
	}
	pilot.Action = "search"
	if !room.apply(pilot, now) || room.search.Site == chosen {
		t.Fatal("nieuwe zoektocht heeft geen nieuwe locatie")
	}
}

func TestCockpitkaderMetBeeldverhoudingEnRotsdak(t *testing.T) {
	weather := seaWeather{}
	pilot := seaPose{Y: 6}
	if !cockpitCanFrame(pilot, 5, 5, 9, 16.0/9, 0, weather) || cockpitCanFrame(pilot, 5, 5, 9, .7, 0, weather) {
		t.Fatal("de beeldverhouding verandert het zichtbare kader niet correct")
	}
	if cockpitCanFrame(seaPose{X: -5, Y: 7, Z: 60}, 0, 7, 66, 16.0/9, 0, weather) {
		t.Fatal("een doel achter de rotswand telt mee")
	}
	if !cockpitCanFrame(seaPose{Y: 7, Z: 60}, 0, 6, 68, 16.0/9, 0, weather) {
		t.Fatal("een zichtbaar doel in de grot telt niet mee")
	}
}

func TestRegenKeertAllePilotenOmEnBlokkeertVertrek(t *testing.T) {
	now := time.Now()
	room := newSea(now)
	for _, id := range []string{"piloot01", "piloot02"} {
		if !room.apply(seaCommand{Action: "start", Client: id}, now) {
			t.Fatal("opstijgen geweigerd")
		}
	}
	if !room.apply(seaCommand{Action: "fault", Client: "piloot01", Fault: "regen"}, now) {
		t.Fatal("regen geweigerd")
	}
	for _, id := range []string{"piloot01", "piloot02"} {
		if f := room.frame(id, now); f.Mode != "terugkeer" || f.Fault != "regen" || f.Weather.Kind != "regen" {
			t.Fatalf("weer of terugkeer ontbreekt bij %s: %+v", id, f)
		}
	}
	if room.apply(seaCommand{Action: "start", Client: "piloot03"}, now) {
		t.Fatal("opgestegen tijdens regen")
	}
}
