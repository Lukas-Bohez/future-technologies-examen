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
	if !send("reset", "meekijker", 0) || send("start", "piloot01", 0) || !send("start", "piloot01", 1) {
		t.Fatal("generatiecontrole")
	}
	if s.state.N != 1000 || send("input", "meekijker", 1) {
		t.Fatal("zwerm of pilootrol")
	}
	for i := 0; i < 800; i++ {
		s.apply(seaCommand{Action: "input", Client: "piloot01", X: 1, Y: -1, Revision: 1}, now)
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
	if s.state.Mode != "verbinding weg" || send("input", "piloot01", 1) {
		t.Fatal("verloren verbinding")
	}
	if !send("stop", "meekijker", 1) || s.state.Mode != "stil" {
		t.Fatal("noodstop vanaf tweede scherm")
	}
}
