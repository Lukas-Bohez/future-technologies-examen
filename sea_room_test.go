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
	if s.state.N != 1000 || send("input", "meekijker", 2) {
		t.Fatal("zwerm of pilootrol")
	}
	for i := 0; i < 800; i++ {
		s.apply(seaCommand{Action: "input", Client: "piloot01", X: 1, Y: -1, Revision: 2}, now)
		now = now.Add(50 * time.Millisecond)
		s.advance(now)
		if s.state.Gap < 1.2-1e-8 {
			t.Fatal("water geraakt")
		}
	}
	if !s.state.Warning {
		t.Fatal("alarm ontbreekt")
	}
	now = now.Add(3 * time.Second)
	s.advance(now)
	if s.state.Mode != "terugkeer" || s.state.Fault != "verbinding" || send("input", "piloot01", 2) {
		t.Fatal("verloren verbinding")
	}
	if !send("stop", "meekijker", 2) || s.state.Mode != "stil" {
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
	s.state.X, s.state.Z = 16, -12
	pilot.Action, pilot.X = "input", 1
	if !s.apply(pilot, now) {
		t.Fatal("invoer geweigerd")
	}
	now = now.Add(2 * time.Second)
	s.advance(now)
	if s.state.Mode != "terugkeer" || s.state.Fault != "verbinding" || s.state.X >= 16 || s.apply(pilot, now) {
		t.Fatalf("verbinding weg zonder afgebroken besturing: %+v", s.state)
	}
	for range 500 {
		now = now.Add(50 * time.Millisecond)
		s.advance(now)
	}
	if s.state.Mode != "geland" || s.state.X != 0 || s.state.Z != 0 || s.apply(pilot, now) {
		t.Fatalf("landing na verbindingsverlies niet afgerond: %+v", s.state)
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
			s.state.X, s.state.Z = 16, -12
			if !s.apply(seaCommand{Action: "fault", Client: "meekijker", Fault: fault}, now) {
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
				if s.state.Mode != "onbekend" {
					t.Fatal("uitkomst vermiste drone moet onbekend blijven")
				}
			} else if s.state.Mode != "geland" || s.state.X != 0 || s.state.Z != 0 {
				t.Fatalf("terugkeer niet afgerond: %+v", s.state)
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
	if f := s.state; f.Yaw < 1.5 || f.Pitch <= 0 || f.Pitch >= .175 || f.X <= 0 || f.Z >= f.X {
		t.Fatalf("pitch stuurt niet mee met de neus: %+v", f)
	}
	speed, pitch := s.vx, s.state.Pitch
	command.Z = 0
	s.apply(command, now)
	s.advance(now.Add(50 * time.Millisecond))
	if s.vx <= 0 || s.vx >= speed || s.state.Pitch <= 0 || s.state.Pitch >= pitch {
		t.Fatal("de drone moet afvlakken en geleidelijk afremmen")
	}
}
