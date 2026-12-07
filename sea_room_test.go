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

func TestGedeeldeHoepelWerktInBeideRichtingen(t *testing.T) {
	ring := seaObjectiveRing{X: 10, Y: 6, Z: 20, Radius: 2.1, Yaw: math.Pi / 2}
	left, right := seaPose{X: 9, Y: 6, Z: 20}, seaPose{X: 11, Y: 6, Z: 20}
	if !ring.crossed(left, right) || !ring.crossed(right, left) {
		t.Fatal("beide passages door het midden moeten tellen")
	}
	if ring.crossed(seaPose{X: 10, Y: 6, Z: 20}, right) || ring.crossed(right, seaPose{X: 12, Y: 6, Z: 20}) {
		t.Fatal("vertrek vanuit het ringvlak en vliegen aan dezelfde kant tellen niet")
	}
	left.Y, right.Y = 10, 10
	if ring.crossed(left, right) || ring.crossed(right, left) {
		t.Fatal("van beide kanten moet de drone door de opening vliegen")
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

func TestReddingsdoelenEnHoepelsWordenDirectVervangen(t *testing.T) {
	now := time.Now()
	s := newSea(now)
	first, firstRing := s.people[0], s.rings[0]
	if !s.replaceTarget(first.ID, first.X, first.Z) || len(s.people) != activeObjectives ||
		s.people[0].Serial == first.Serial || s.people[0].ID != first.ID || s.rescued != 1 {
		t.Fatalf("reddingsdoel werd niet direct vervangen: %+v", s.people[0])
	}
	if !s.replaceRing(firstRing.ID, firstRing.X, firstRing.Z) || len(s.rings) != activeObjectives ||
		s.rings[0].ID != firstRing.ID || s.ringsCollected != 1 {
		t.Fatalf("hoepel werd niet direct vervangen: %+v", s.rings[0])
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
	x, z, limited := seaCoast.limitFlight(400, 400)
	if !limited || math.Hypot(x-seaCoast.Radio.X, z-seaCoast.Radio.Z) > seaCoast.Radio.Range+1e-8 {
		t.Fatal("zendergrens ontbreekt")
	}
}

func TestFrameDeeltWereldseedMetAllePiloten(t *testing.T) {
	s := newSea(time.Now())
	frame := s.frame("piloot01", time.Now())
	if frame.Seed != s.seed || frame.Seed == 0 {
		t.Fatalf("wereldseed ontbreekt in de gedeelde staat: frame=%d room=%d", frame.Seed, s.seed)
	}
	if len(frame.Targets) != activeObjectives || len(frame.Rings) != activeObjectives {
		t.Fatalf("actieve gedeelde doelen ontbreken: %d reddingen, %d hoepels", len(frame.Targets), len(frame.Rings))
	}
}

func TestWereldEnDoelenBlijvenDeterministischEnBinnenChunklimiet(t *testing.T) {
	first, second := newSea(time.Now()), newSea(time.Now().Add(time.Hour))
	if first.seed != defaultWorldSeed || first.seed != second.seed ||
		len(first.people) != activeObjectives || len(first.rings) != activeObjectives {
		t.Fatal("de wereldseed of het vaste aantal actieve doelen is gewijzigd")
	}
	counts := make(map[[2]int]int)
	add := func(x, z float64) {
		key := [2]int{int(math.Floor(x / objectiveChunkSize)), int(math.Floor(z / objectiveChunkSize))}
		counts[key]++
	}
	for i, target := range first.people {
		if target != second.people[i] {
			t.Fatalf("reddingsdoel %d verschilt bij dezelfde seed", target.ID)
		}
		add(target.X, target.Z)
	}
	for i, ring := range first.rings {
		if ring != second.rings[i] {
			t.Fatalf("hoepel %d verschilt bij dezelfde seed", ring.ID)
		}
		add(ring.X, ring.Z)
	}
	for chunk, count := range counts {
		if count > objectiveChunkLimit {
			t.Fatalf("te veel doelen in chunk %v: %d", chunk, count)
		}
	}
}

func TestZenderVerplaatsenGeldtEnkelVoorDeEigenDroneEnOndergrond(t *testing.T) {
	now := time.Now()
	s := newSea(now)
	if !s.takeoff("piloot01", now) || !s.takeoff("piloot02", now) {
		t.Fatal("opstijgen geweigerd")
	}
	a, b := s.pilots["piloot01"], s.pilots["piloot02"]
	startA, startB := *a.radios, *b.radios
	command := seaCommand{Action: "relocate", Client: "piloot01", Revision: s.revision}
	a.X, a.Z = -28, 12
	b.X, b.Z = 0, 317
	b.Mode = "terugkeer"
	if !s.apply(command, now) || a.radios.water != (seaRadioPoint{-28, 12}) || a.radios.land != startA.land {
		t.Fatal("op open water moet alleen de eigen waterzender verplaatsen")
	}
	a.X, a.Z = 14, 43
	if !s.apply(command, now) || a.radios.land != (seaRadioPoint{14, 43}) || a.radios.water != (seaRadioPoint{-28, 12}) {
		t.Fatal("boven land moet alleen de eigen landzender verplaatsen")
	}
	if *b.radios != startB {
		t.Fatal("de zenders van de andere piloot zijn gewijzigd")
	}
	if _, _, limited := a.limitFlight(14, 360); limited {
		t.Fatal("de landzender moet het uitgevallen waterbereik opvangen")
	}
	if _, _, limited := a.limitFlight(-28, -305); limited {
		t.Fatal("de waterzender moet het uitgevallen landbereik opvangen")
	}
	if _, _, limited := a.limitFlight(14, 370); !limited {
		t.Fatal("de drone is buiten het bereik van beide zenders")
	}
	if f := s.frame("piloot01", now); f.RadioX != -28 || f.RadioZ != 12 || f.LandRadioX != 14 || f.LandRadioZ != 43 {
		t.Fatal("eerste piloot ontvangt zijn eigen zenders niet")
	}
	if f := s.frame("piloot02", now); f.RadioX != startB.water.X || f.RadioZ != startB.water.Z ||
		f.LandRadioX != startB.land.X || f.LandRadioZ != startB.land.Z {
		t.Fatal("tweede piloot ontvangt zijn eigen zenders niet")
	}
}

func TestZenderVerplaatsenHoudtEigenDekBinnenBereik(t *testing.T) {
	now := time.Now()
	s := newSea(now)
	if !s.takeoff("piloot01", now) {
		t.Fatal("opstijgen geweigerd")
	}
	command := seaCommand{Action: "relocate", Client: "piloot01", Revision: s.revision}
	pilot := s.pilots["piloot01"]
	start := *pilot.radios
	pilot.X, pilot.Z = 320, 20
	if s.apply(command, now) || *pilot.radios != start {
		t.Fatal("verplaatsing laat het eigen startdek buiten bereik")
	}
}

func TestNoodstopZetAlleenDeZendersVanDeAanvragerTerug(t *testing.T) {
	now := time.Now()
	s := newSea(now)
	s.takeoff("piloot01", now)
	s.takeoff("piloot02", now)
	a, b := s.pilots["piloot01"], s.pilots["piloot02"]
	moved := seaRadios{water: seaRadioPoint{-8, 10}, land: seaRadioPoint{-8, 47}}
	*a.radios, *b.radios = moved, moved
	if !s.apply(seaCommand{Action: "stop", Client: "piloot01"}, now) || a.Mode != "stil" || b.Mode != "stil" {
		t.Fatal("noodstop moet beide piloten stilleggen")
	}
	if *a.radios != defaultSeaRadios(a.Slot) || *b.radios != moved {
		t.Fatal("noodstop moet alleen de zenders van de aanvrager herstellen")
	}
}

func TestSimulatieHervatPositieEnVooruitgangNaNoodstop(t *testing.T) {
	now := time.Now()
	s := newSea(now)
	s.takeoff("piloot01", now)
	s.takeoff("piloot02", now)
	a, b := s.pilots["piloot01"], s.pilots["piloot02"]
	a.X, a.Y, a.Z, a.vx = 0, 7, 18, 3
	a.Training = seaTraining{Kind: "bos", Passed: 2}
	s.apply(seaCommand{Action: "stop", Client: "piloot01"}, now)
	now = now.Add(5 * time.Second)
	s.advance(now)
	if !s.frame("piloot01", now).CanResume || a.X != 0 || a.Y != 7 || a.Z != 18 {
		t.Fatal("noodstop bevriest de positie niet")
	}
	if s.apply(seaCommand{Action: "resume", Client: "piloot01", Revision: s.revision - 1}, now) ||
		!s.apply(seaCommand{Action: "resume", Client: "piloot01", Revision: s.revision}, now) {
		t.Fatal("herstart moet alleen met de actuele revisie lukken")
	}
	if a.Mode != "vlucht" || a.Training.Passed != 2 || a.vx != 0 || a.Z != 18 {
		t.Fatal("herstart moet de positie en voortgang behouden en oude stuurinput wissen")
	}
	if b.Mode != "terugkeer" || b.Fault != "verbinding" {
		t.Fatal("afwezige piloot moet veilig terugkeren")
	}
	s.apply(seaCommand{Action: "stop", Client: "golfwacht-module"}, now)
	if s.frame("piloot01", now).CanResume || s.apply(seaCommand{Action: "resume", Client: "piloot01", Revision: s.revision}, now) {
		t.Fatal("modulealarm mag niet via Herstart worden gelost")
	}
}

func TestHervattenBuitenHersteldZenderbereikKeertZonderSprongTerug(t *testing.T) {
	now := time.Now()
	s := newSea(now)
	s.takeoff("piloot01", now)
	p := s.pilots["piloot01"]
	p.X, p.Y, p.Z = -390, 25, 0
	p.radios.water = seaRadioPoint{-95, 0}
	s.apply(seaCommand{Action: "stop", Client: "piloot01"}, now)
	s.apply(seaCommand{Action: "resume", Client: "piloot01", Revision: s.revision}, now)
	if p.Mode != "terugkeer" || p.Fault != "zenderbereik" {
		t.Fatal("na zenderreset mag een toestel buiten bereik zijn vlucht niet hervatten")
	}
	p.advance(.05, 0, nil, seaWeather{})
	if p.X <= -390 || p.X > -389.75 {
		t.Fatalf("terugkeer springt naar het bereik in plaats van erheen te vliegen: %v", p.X)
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

func TestEenDroneBovenJeMagDeGolfbeveiligingNietBlokkeren(t *testing.T) {
	const z, dt = -10.0, .05
	weather := seaWeather{Kind: "wind"}
	var risingAt float64
	for i := 1; i < 300; i++ {
		clock := float64(i) * dt
		before := seaFloor(0, 5, z, clock, 0, 0, nil, weather)
		after := seaFloor(0, 5, z, clock+dt, 0, 0, nil, weather)
		if after-before > .15 {
			risingAt = clock
			break
		}
	}
	if risingAt == 0 {
		t.Fatal("geen stijgende golf in het proefscenario")
	}
	for i := 0; i < 12; i++ {
		now := time.Now()
		room := newSea(now)
		if !room.takeoff("onderste", now) || !room.takeoff("bovenste", now) {
			t.Fatal("opstijgen geweigerd")
		}
		room.t, room.weather, room.people = risingAt, weather, nil
		floor := seaFloor(0, 5, z, risingAt, 0, 0, nil, weather, room.seed)
		lower, upper := room.pilots["onderste"], room.pilots["bovenste"]
		lower.X, lower.Y, lower.Z, lower.Gap = 0, floor+seaBegrenzer, z, seaBegrenzer
		upper.X, upper.Y, upper.Z = lower.X, lower.Y+1.16, lower.Z
		lower.input = seaCommand{Y: -1}
		room.advance(now.Add(50 * time.Millisecond))
		floor = seaFloor(lower.X, lower.Y, lower.Z, room.t, 0, 0, nil, weather, room.seed)
		if !lower.TrafficLimit || lower.Y-floor < seaBegrenzer-1e-8 || lower.vy < 0 {
			t.Fatalf("de onderste drone verloor vrije hoogte: %+v, vloer %.2f", lower.seaPose, floor)
		}
		if upper.Y-lower.Y < 1.15-1e-8 {
			t.Fatalf("de bovenste drone maakte geen plaats: %.2f tegenover %.2f", upper.Y, lower.Y)
		}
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
	for i := 1; i <= 300 && room.search.Scouting; i++ {
		room.search.advance(.05, float64(i)*.05, seaWeather{})
	}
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

func TestVerkennerBevestigtAlleenWatZijnCameraZiet(t *testing.T) {
	for _, site := range seaCoast.SearchSites {
		search := seaSearch{Site: site.Sector, X: site.X, Y: seaCoast.ground(site.X, site.Z) + .5, Z: site.Z,
			ScoutX: -26, Scouting: true}
		search.advance(.05, .05, seaWeather{})
		if search.Hint != "" {
			t.Fatal("één waarneming mag geen sectormelding geven")
		}
		for i := 2; i <= 300 && search.Hint == ""; i++ {
			search.advance(.05, float64(i)*.05, seaWeather{})
		}
		if search.Hint != site.Sector || search.ScoutX >= search.X {
			t.Fatalf("geen camerabevestiging vóór passage bij %s: %+v", site.Sector, search)
		}
	}
	search := seaSearch{Site: "proef", X: -6, Y: 2, Z: 44, ScoutX: 8, Scouting: true, visibleFor: .3}
	search.advance(.1, 0, seaWeather{})
	if search.Hint != "" || search.visibleFor != 0 {
		t.Fatal("voorbijvliegen mag de fles achter de camera niet zichtbaar maken")
	}
	search.advance(.1, .1, seaWeather{Kind: "regen"})
	if search.Hint != "" || search.ScoutX >= 8.4 {
		t.Fatal("bij regen moet de verkenner terugkeren")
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

func TestCockpitfotoBegrenstWerkelijkeAfstand(t *testing.T) {
	pilot, weather := seaPose{Y: 6}, seaWeather{}
	if !cockpitCanFrame(pilot, 0, 5, 18, 16.0/9, 0, weather) {
		t.Fatal("zichtbaar doel binnen bereik geweigerd")
	}
	if cockpitCanFrame(pilot, 0, 5, 19, 16.0/9, 0, weather) || cockpitCanFrame(pilot, 9, 5, 17, 16.0/9, 0, weather) {
		t.Fatal("doel buiten de werkelijke fotoafstand aanvaard")
	}
}

func TestGedeeldeKeeropdrachtGeldtEnkelTijdensEenVlucht(t *testing.T) {
	now := time.Now()
	room := newSea(now)
	command := seaCommand{Action: "turnaround", Client: "piloot01"}
	if room.apply(command, now) || !room.takeoff(command.Client, now) || !room.apply(command, now) {
		t.Fatal("keeropdracht moet alleen tijdens de vlucht slagen")
	}
	pilot := room.pilots[command.Client]
	pilot.input.Z = 1
	for i := 0; pilot.turnRemaining > 0 && i < 60; i++ {
		pilot.advance(.05, float64(i)*.05, nil, seaWeather{})
	}
	if math.Abs(pilot.Yaw-math.Pi) > 1e-8 || pilot.Z != 0 {
		t.Fatalf("drone draaide niet ter plaatse: %+v", pilot.seaPose)
	}
	if !room.apply(command, now) || !room.apply(seaCommand{Action: "fault", Fault: "batterij", Client: command.Client}, now) {
		t.Fatal("storing moet de keeropdracht overnemen")
	}
	pilot.advance(.05, 2, nil, seaWeather{})
	if pilot.turnRemaining != 0 || room.apply(command, now) {
		t.Fatal("keeropdracht mag niet hervatten tijdens een terugkeer")
	}
}

func TestGedeeldeBoostVersneltHorizontaal(t *testing.T) {
	start := seaPlayer{seaPose: seaPose{Mode: "vlucht", Y: 12}}
	normal := seaPilot{seaPlayer: start, input: seaCommand{Z: 1}}
	boosted := seaPilot{seaPlayer: start, input: seaCommand{Z: 1, Boost: true}}
	const dt = 1.0 / 60
	for tick := 0; tick < 60; tick++ {
		normal.advance(dt, float64(tick)*dt, nil, seaWeather{})
		boosted.advance(dt, float64(tick)*dt, nil, seaWeather{})
	}
	if boosted.vz <= 2*normal.vz || boosted.Y != normal.Y {
		t.Fatalf("boost veranderde de snelheid of hoogte onjuist: snelheden %.2f en %.2f", normal.vz, boosted.vz)
	}
	boosted.input.Boost = false
	for tick := 60; tick < 120; tick++ {
		boosted.advance(dt, float64(tick)*dt, nil, seaWeather{})
	}
	if math.Abs(boosted.vz-7) >= .3 {
		t.Fatalf("boost blijft actief na loslaten: %.2f", boosted.vz)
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

// In het spel kies je welke speler de golfwacht-module volgt. Onzin wordt
// geweigerd, en de keuze blijft na een nieuwe oefening.
func TestKeuzeGolfwachtSpeler(t *testing.T) {
	now := time.Now()
	s := newSea(now)
	if f := s.frame("meekijker", now); f.Golfwacht != -1 {
		t.Fatalf("begin: %d, wil -1 (automatisch)", f.Golfwacht)
	}
	if !s.apply(seaCommand{Action: "golfwacht", Client: "speler02", Target: 1}, now) {
		t.Fatal("keuze speler 2 geweigerd")
	}
	for _, slecht := range []int{-3, 8, 99} {
		if s.apply(seaCommand{Action: "golfwacht", Client: "speler02", Target: slecht}, now) {
			t.Errorf("dek %d aanvaard", slecht)
		}
	}
	if s.apply(seaCommand{Action: "golfwacht", Client: "kort", Target: 0}, now) {
		t.Error("ongeldige client aanvaard")
	}
	s.apply(seaCommand{Action: "reset", Client: "meekijker", N: 6, Revision: s.revision}, now)
	if f := s.frame("meekijker", now); f.Golfwacht != 1 {
		t.Fatalf("na nieuwe oefening: %d, wil 1", f.Golfwacht)
	}
	if !s.apply(seaCommand{Action: "golfwacht", Client: "speler02", Target: -2}, now) || s.frame("meekijker", now).Golfwacht != -2 {
		t.Fatal("module uitzetten lukt niet")
	}
	if !s.apply(seaCommand{Action: "golfwacht", Client: "speler02", Target: -1}, now) || s.frame("meekijker", now).Golfwacht != -1 {
		t.Fatal("terug naar automatisch lukt niet")
	}
}

// Het vinkje "Piepen" gaat mee met de stuurberichten en staat in /api/sea,
// zodat de brug de golfwacht-module kan laten zwijgen.
func TestPiepenUitGaatMeeNaarDeBrug(t *testing.T) {
	now := time.Now()
	s := newSea(now)
	if !s.apply(seaCommand{Action: "start", Client: "piloot01"}, now) {
		t.Fatal("start geweigerd")
	}
	stil := func() bool {
		for _, p := range s.frame("meekijker", now).Peers {
			return p.Stil
		}
		t.Fatal("geen piloot in het frame")
		return false
	}
	s.apply(seaCommand{Action: "input", Client: "piloot01", Revision: s.revision, Stil: true}, now)
	if !stil() {
		t.Fatal("piepen uit komt niet in het frame")
	}
	s.apply(seaCommand{Action: "input", Client: "piloot01", Revision: s.revision}, now)
	if stil() {
		t.Fatal("piepen weer aan komt niet in het frame")
	}
}
