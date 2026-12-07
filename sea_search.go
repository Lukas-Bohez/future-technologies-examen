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
}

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

func (s *seaSearch) advance(dt float64, returning bool) {
	if !s.Scouting {
		return
	}
	if returning {
		s.ScoutX = math.Max(-26, s.ScoutX-dt*4)
		return
	}
	s.ScoutX = math.Min(26, s.ScoutX+dt*4)
	if s.ScoutX >= s.X {
		s.Hint = s.Site
	}
	if s.ScoutX == 26 {
		s.Scouting = false
	}
}

func (s seaSearch) canPhotograph(p seaPose) bool {
	dx, dz := s.X-p.X, s.Z-p.Z
	distance := math.Hypot(dx, dz)
	height := p.Y - s.Y
	return s.Site != "" && !s.Found && distance >= 2 && distance <= 12 && height >= 1.5 && height <= 8 &&
		(dx*math.Sin(p.Yaw)+dz*math.Cos(p.Yaw))/distance >= math.Cos(math.Pi/8)
}
