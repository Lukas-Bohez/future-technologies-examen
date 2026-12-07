package main

import (
	"testing"
	"time"
)

func TestMaanpoortHoudtSpelersEnWeerPerWereld(t *testing.T) {
	now := time.Now()
	s := newSea(now)
	s.takeoff("piloot01", now)
	s.takeoff("piloot02", now)
	a, b := s.pilots["piloot01"], s.pilots["piloot02"]
	a.Training = seaTraining{Kind: "bos", Passed: 2}
	command := seaCommand{Action: "portal", Client: "piloot01", Revision: s.revision}
	if s.apply(command, now) {
		t.Fatal("poort werkt buiten bereik")
	}
	a.X, a.Y, a.Z = earthGate.X, earthGate.Y, earthGate.Z
	if !s.apply(command, now) || a.Realm != moonRealm || a.Z != moonGate.Z || b.Realm != "" || a.Training.Kind != "grot" {
		t.Fatal("poort verplaatst niet uitsluitend de aanvrager")
	}
	if s.apply(seaCommand{Action: "relocate", Client: "piloot01", Revision: s.revision}, now) {
		t.Fatal("aardse zender mag vanaf de maan niet worden verplaatst")
	}
	if !s.apply(seaCommand{Action: "fault", Client: "piloot02", Fault: "regen", Revision: s.revision}, now) ||
		a.Mode != "vlucht" || b.Mode != "terugkeer" || s.apply(command, now) {
		t.Fatal("regen op aarde mag de maanvlucht niet afbreken")
	}
	s.weather = seaWeather{}
	a.Training.Passed = 1
	if !s.apply(command, now) || a.Realm != "" || a.Z != earthGate.Z {
		t.Fatal("terugkeerpoort brengt de piloot niet naar zee")
	}
	if a.Training.Kind != "bos" || a.Training.Passed != 2 {
		t.Fatal("de kustpoort herstelt het bosparcours niet")
	}
	if !s.apply(command, now) || a.Training.Kind != "grot" || a.Training.Passed != 1 {
		t.Fatal("de maanpoort herstelt de maanredding niet")
	}
}

func TestMaanKanOnderGrondVliegenEnLanden(t *testing.T) {
	p := seaPilot{seaPlayer: seaPlayer{seaPose: seaPose{Realm: moonRealm, Mode: "vlucht", Y: -2.6, Z: 18}}}
	p.input = seaCommand{Z: 1}
	for step := range 45 {
		p.advanceMoon(.05, float64(step)*.05)
	}
	if p.Z < 26 || p.Y >= -1.3 || p.Gap <= 0 {
		t.Fatalf("drone vloog niet onder het oppervlak: %+v", p.seaPose)
	}
	if !moonBlocked(2, -.9, 29) || !moonBlocked(-9, -3, 29) || moonBlocked(12, -3, 29) || moonBlocked(21, -.9, 29) {
		t.Fatal("plafond, zijwand, zijgrot of schacht is verkeerd begrensd")
	}
	p.input = seaCommand{}
	p.Mode = "terugkeer"
	for step := range 120 {
		if p.active() {
			p.advanceMoon(.05, float64(step)*.05)
		}
	}
	if p.Mode != "geland" || p.Y >= -1.3 {
		t.Fatal("lage batterij landt niet op de grotbodem")
	}
}

func TestMaanarenaVoorspeltBotsingEnBlijftVrijBijTerugkeer(t *testing.T) {
	p := seaPilot{seaPlayer: seaPlayer{seaPose: seaPose{Realm: moonRealm, Mode: "vlucht", X: -31, Y: 4, Z: -7}}, vz: 8}
	if arenaCollision(p.X, p.Y, p.Z, 1.8) {
		t.Fatal("beginpositie staat al in de aanval")
	}
	p.dodgeArena(1.8)
	if p.AlertIn != 1 || p.Ontwijkt != "arena" || p.vy <= 0 ||
		arenaForecast(p.X, p.Y, p.Z, p.vx, p.vy, p.vz, 1.8) != 0 {
		t.Fatal("de aangepaste vliegbaan moet vrij blijven vóór de aanval")
	}
	p.X, p.Y, p.Z = -31, 5, 4
	if p.nabij(1.8) >= 1.2 || p.nabij(4) <= 1.2 {
		t.Fatal("Golfwacht moet de naderende aanval apart van de vloer meten")
	}
	p.X, p.Y, p.Z, p.Mode = -31, 4, -1.5, "terugkeer"
	p.vx, p.vy, p.vz = 0, 0, 0
	for step := range 650 {
		clock := float64(step) * .05
		p.advanceMoon(.05, clock)
		if arenaCollision(p.X, p.Y, p.Z, clock+.05) {
			t.Fatalf("landingsroute raakt arena in stap %d", step)
		}
		if p.Mode == "geland" {
			if p.Z > -15 {
				t.Fatal("drone landde in de arena")
			}
			return
		}
	}
	t.Fatal("noodlanding kon de arena niet verlaten")
}
