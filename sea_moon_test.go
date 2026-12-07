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
	command := seaCommand{Action: "portal", Client: "piloot01", Revision: s.revision}
	if s.apply(command, now) {
		t.Fatal("poort werkt buiten bereik")
	}
	a.X, a.Y, a.Z = earthGate.X, earthGate.Y, earthGate.Z
	if !s.apply(command, now) || a.Realm != moonRealm || a.Z != moonGate.Z || b.Realm != "" {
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
	if !s.apply(command, now) || a.Realm != "" || a.Z != earthGate.Z {
		t.Fatal("terugkeerpoort brengt de piloot niet naar zee")
	}
}

func TestMaanKanOnderGrondVliegenEnLanden(t *testing.T) {
	p := seaPilot{seaPlayer: seaPlayer{seaPose: seaPose{Realm: moonRealm, Mode: "vlucht", Y: -2.6, Z: 18}}}
	p.input = seaCommand{Z: 1}
	for range 45 {
		p.advanceMoon(.05)
	}
	if p.Z < 26 || p.Y >= -1.3 || p.Gap <= 0 {
		t.Fatalf("drone vloog niet onder het oppervlak: %+v", p.seaPose)
	}
	if !moonBlocked(2, -.9, 29) || !moonBlocked(-9, -3, 29) || moonBlocked(12, -3, 29) || moonBlocked(21, -.9, 29) {
		t.Fatal("plafond, zijwand, zijgrot of schacht is verkeerd begrensd")
	}
	p.input = seaCommand{}
	p.Mode = "terugkeer"
	for range 120 {
		if p.active() {
			p.advanceMoon(.05)
		}
	}
	if p.Mode != "geland" || p.Y >= -1.3 {
		t.Fatal("lage batterij landt niet op de grotbodem")
	}
}
