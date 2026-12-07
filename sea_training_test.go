package main

import (
	"math"
	"testing"
)

func TestReddingstrainingVereistAlleDoorgangenEnZichtbarePersoon(t *testing.T) {
	tests := []struct {
		kind  string
		pilot seaPose
	}{
		{"bos", seaPose{X: 2, Y: 6.4, Z: 69}},
		{"grot", seaPose{Realm: moonRealm, X: 11, Y: -3, Z: 30, Yaw: math.Pi / 2}},
	}
	for _, test := range tests {
		t.Run(test.kind, func(t *testing.T) {
			route := trainingRoutes[test.kind]
			training := seaTraining{Kind: test.kind}
			if training.photograph(test.pilot, 1.77, 0, seaWeather{}) {
				t.Fatal("foto telt vóór het parcours")
			}
			for i, gate := range route.gates {
				sin, cos := math.Sincos(gate.Yaw)
				a := seaPose{Realm: route.realm, X: gate.X - sin, Y: gate.Y, Z: gate.Z - cos}
				b := seaPose{Realm: route.realm, X: gate.X + sin, Y: gate.Y, Z: gate.Z + cos}
				training.advance(a, b)
				if training.Passed != i+1 {
					t.Fatalf("doorgang %d werd niet bevestigd", i+1)
				}
			}
			wrongYaw := test.pilot
			wrongYaw.Yaw += math.Pi
			if training.photograph(wrongYaw, 1.77, 0, seaWeather{}) {
				t.Fatal("foto telt buiten het scherm")
			}
			if !training.photograph(test.pilot, 1.77, 0, seaWeather{}) || !training.Complete {
				t.Fatal("geldige foto voltooit de missie niet")
			}
			if training.photograph(test.pilot, 1.77, 0, seaWeather{}) {
				t.Fatal("dezelfde redding kan twee keer worden bevestigd")
			}
		})
	}
}
