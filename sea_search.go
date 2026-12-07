package main

import (
	"math"
	"math/rand/v2"
)

type seaSearchSite struct {
	X, Z   float64
	Sector string
}

type seaSearch struct {
	Site, Hint string
	X, Y, Z    float64
	ScoutX     float64
	Scouting   bool
	Found      bool
	visibleFor float64
}

const scoutScanTime = .35

func startSeaSearch(previous seaSearch) seaSearch {
	sites := seaCoast.SearchSites
	index := rand.IntN(len(sites))
	if sites[index].Sector == previous.Site {
		index = (index + 1) % len(sites)
	}
	site := sites[index]
	return seaSearch{Site: site.Sector, X: site.X, Y: seaCoast.ground(site.X, site.Z) + .5, Z: site.Z,
		ScoutX: -26, Scouting: true}
}

func (s *seaSearch) advance(dt, t float64, weather seaWeather) {
	if !s.Scouting {
		return
	}
	if weather.active(t) {
		s.ScoutX = math.Max(-26, s.ScoutX-dt*4)
		s.visibleFor = 0
		return
	}
	s.ScoutX = math.Min(26, s.ScoutX+dt*4)
	if s.Hint == "" {
		pose := seaPose{X: s.ScoutX, Y: 10, Z: 44, Yaw: math.Pi / 2, Pitch: .55}
		if cockpitCanFrame(pose, s.X, s.Y, s.Z, 16.0/9, t, weather) {
			s.visibleFor += dt
		} else {
			s.visibleFor = 0
		}
		if s.visibleFor >= scoutScanTime {
			s.Hint = s.Site
		}
	}
	if s.ScoutX == 26 {
		s.Scouting = false
	}
}

func (s seaSearch) canPhotograph(p seaPose, aspect, t float64, weather seaWeather) bool {
	return s.Site != "" && !s.Found && cockpitCanFrame(p, s.X, s.Y, s.Z, aspect, t, weather)
}
