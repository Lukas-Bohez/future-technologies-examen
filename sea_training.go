package main

import "math"

type seaTraining struct {
	Kind     string
	Passed   int
	Complete bool
}

type seaTrainingRoute struct {
	realm  string
	gates  []seaObjectiveRing
	rescue seaPose
}

var trainingRoutes = map[string]seaTrainingRoute{
	"bos": {
		gates: []seaObjectiveRing{
			{X: 0, Y: 6.7, Z: 50, Radius: 2.1},
			{X: 1, Y: 6.8, Z: 57, Radius: 2.1},
			{X: 0, Y: 6.7, Z: 63, Radius: 1.75},
			{X: 0, Y: 6.8, Z: 68, Radius: 1.75},
		},
		rescue: seaPose{X: 2, Y: 4.9, Z: 74},
	},
	"grot": {
		realm: moonRealm,
		gates: []seaObjectiveRing{
			{X: 0, Y: -3, Z: 22, Radius: 1.85},
			{X: 10, Y: -3, Z: 30, Radius: 1.85, Yaw: math.Pi / 2},
		},
		rescue: seaPose{X: 16, Y: -4.65, Z: 30},
	},
}

func (p *seaPilot) trainingForRealm() {
	switch p.Training.Kind {
	case "bos":
		p.forestTraining = p.Training
	case "grot":
		p.caveTraining = p.Training
	}
	if p.Realm == moonRealm {
		p.Training = p.caveTraining
		p.Training.Kind = "grot"
	} else {
		p.Training = p.forestTraining
		p.Training.Kind = "bos"
	}
}

func (t *seaTraining) advance(previous, current seaPose) {
	route, exists := trainingRoutes[t.Kind]
	if !exists || t.Complete || t.Passed >= len(route.gates) || previous.Realm != route.realm || current.Realm != route.realm {
		return
	}
	if route.gates[t.Passed].crossed(previous, current) {
		t.Passed++
	}
}

func (t *seaTraining) photograph(p seaPose, aspect, clock float64, weather seaWeather) bool {
	route, exists := trainingRoutes[t.Kind]
	if !exists || t.Complete || t.Passed != len(route.gates) || p.Realm != route.realm {
		return false
	}
	target := route.rescue
	if !cockpitCanFrame(p, target.X, target.Y, target.Z, aspect, clock, weather) {
		return false
	}
	t.Complete = true
	return true
}
