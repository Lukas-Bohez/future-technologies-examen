package main

import (
	"testing"
	"time"
)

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
	pilot.advance(0, 0, seaCoast.People)
	if pilot.AlertIn <= 0 || pilot.AlertIn > 1.5 || pilot.Warning || pilot.Intervening || pilot.Y != 7.5 {
		t.Fatalf("vroegtijdige waarschuwing ontbreekt: %+v", pilot.seaPose)
	}
	pilot.input.Y = -1
	for i := 0; i < 100; i++ {
		pilot.advance(1.0/60, float64(i)/60, seaCoast.People)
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
	p.advance(.05, 0, seaCoast.People)
	if p.Ring != 1 || !p.Assisted {
		t.Fatalf("ringpassage of assistentie ontbreekt: %+v", p.seaPlayer)
	}
}
