package main

import "math"

const (
	activeObjectives        = 9
	objectiveChunkSize      = 64
	objectiveChunkLimit     = 2
	objectiveSearchAttempts = 4096
)

type objectivePoint struct {
	X, Z float64
}

type seaObjectiveRing struct {
	ID          int
	X, Y, Z     float64
	Radius, Yaw float64
}

func (r seaObjectiveRing) crossed(previous, current seaPose) bool {
	nx, nz := math.Sin(r.Yaw), math.Cos(r.Yaw)
	before := (previous.X-r.X)*nx + (previous.Z-r.Z)*nz
	after := (current.X-r.X)*nx + (current.Z-r.Z)*nz
	if before == 0 || before*after > 0 {
		return false
	}
	fraction := -before / (after - before)
	x := previous.X + (current.X-previous.X)*fraction
	y := previous.Y + (current.Y-previous.Y)*fraction
	z := previous.Z + (current.Z-previous.Z)*fraction
	return math.Hypot(math.Hypot(x-r.X, z-r.Z), y-r.Y) <= r.Radius-.55
}

func objectiveCandidate(seed uint32, serial, attempt int, focusX, focusZ float64) (objectivePoint, uint32) {
	mixed := seed ^ uint32(serial)*0x9e3779b1 ^ uint32(attempt+1)*0x85ebca77
	originX, originZ := int(math.Floor(focusX/objectiveChunkSize)), int(math.Floor(focusZ/objectiveChunkSize))
	chunkX := originX + int(worldHash(serial+attempt*37, serial*5-attempt, mixed)%5) - 2
	chunkZ := originZ + int(worldHash(attempt*7-serial, serial*11+attempt, mixed^0x51ed270b)%5) - 2
	x := float64(chunkX*objectiveChunkSize+8) + float64(worldHash(chunkX*31+serial+attempt, chunkZ*17-serial, mixed))/0x100000000*48
	z := float64(chunkZ*objectiveChunkSize+8) + float64(worldHash(chunkX*19-attempt, chunkZ*23+serial, mixed^0x2c1b3c6d))/0x100000000*48
	return objectivePoint{X: x, Z: z}, worldHash(serial+attempt*13, chunkX-chunkZ, mixed^0x165667b1)
}

func objectiveChunk(point objectivePoint) (int, int) {
	return int(math.Floor(point.X / objectiveChunkSize)), int(math.Floor(point.Z / objectiveChunkSize))
}

func objectivePlacementAllowed(point objectivePoint, active []objectivePoint, radioX, radioZ float64) bool {
	if math.Hypot(point.X-radioX, point.Z-radioZ) > seaCoast.Radio.Range-12 {
		return false
	}
	x, z := objectiveChunk(point)
	count := 0
	for _, other := range active {
		ox, oz := objectiveChunk(other)
		if x == ox && z == oz {
			count++
		}
		if math.Hypot(point.X-other.X, point.Z-other.Z) < 12 {
			return false
		}
	}
	return count < objectiveChunkLimit
}

func (s *seaRoom) activeObjectivePoints(excludeTarget, excludeRing int) []objectivePoint {
	points := make([]objectivePoint, 0, len(s.people)+len(s.rings))
	for _, target := range s.people {
		if target.ID != excludeTarget {
			points = append(points, objectivePoint{target.X, target.Z})
		}
	}
	for _, ring := range s.rings {
		if ring.ID != excludeRing {
			points = append(points, objectivePoint{ring.X, ring.Z})
		}
	}
	return points
}

func (s *seaRoom) spawnTarget(id int, serial uint32, focusX, focusZ, availableAt float64, active []objectivePoint) (seaTarget, bool) {
	for attempt := 0; attempt < objectiveSearchAttempts; attempt++ {
		point, _ := objectiveCandidate(s.seed, int(serial), attempt, focusX, focusZ)
		if math.Hypot(point.X-focusX, point.Z-focusZ) > 160 || !objectivePlacementAllowed(point, active, seaCoast.Radio.X, seaCoast.Radio.Z) {
			continue
		}
		ground := seaCoast.ground(point.X, point.Z, s.seed)
		if math.IsInf(ground, -1) {
			return seaTarget{ID: id, Serial: serial, X: point.X, Z: point.Z, Top: .5, Swimmer: true, Kind: "zwemmer", AvailableAt: availableAt}, true
		}
		if seaCoast.blocked(point.X, ground+1, point.Z, s.seed) {
			continue
		}
		kind := proceduralBiomeAt(point.X, point.Z, s.seed)
		switch kind {
		case "woestijn":
			kind = "zand"
		case "gebergte":
			kind = "rots"
		case "bos":
			kind = "bos"
		default:
			kind = "strand"
		}
		top := ground + 1.8
		if kind == "zand" {
			top = ground + .4
		}
		return seaTarget{ID: id, Serial: serial, X: point.X, Z: point.Z, Top: top, Kind: kind, AvailableAt: availableAt}, true
	}
	return seaTarget{}, false
}

func (s *seaRoom) spawnRing(id int, serial uint32, focusX, focusZ float64, active []objectivePoint) (seaObjectiveRing, bool) {
	for attempt := 0; attempt < objectiveSearchAttempts; attempt++ {
		point, roll := objectiveCandidate(s.seed, int(serial), attempt, focusX, focusZ)
		if math.Hypot(point.X-focusX, point.Z-focusZ) > 160 || !objectivePlacementAllowed(point, active, seaCoast.Radio.X, seaCoast.Radio.Z) {
			continue
		}
		ground := seaCoast.ground(point.X, point.Z, s.seed)
		y := 4.8
		if !math.IsInf(ground, -1) {
			y = math.Min(seaCoast.Ceiling-3, math.Max(4, ground+5))
		}
		if seaCoast.blocked(point.X, y, point.Z, s.seed) {
			continue
		}
		return seaObjectiveRing{ID: id, X: point.X, Y: y, Z: point.Z, Radius: 2.1,
			Yaw: float64(roll) / 0x100000000 * 2 * math.Pi}, true
	}
	return seaObjectiveRing{}, false
}

func (s *seaRoom) replaceTarget(id int, focusX, focusZ float64) bool {
	for i, target := range s.people {
		if target.ID != id {
			continue
		}
		serial := s.objectiveSerial + 1
		active := s.activeObjectivePoints(id, 0)
		replacement, ok := s.spawnTarget(id, serial, focusX, focusZ, s.t, active)
		if !ok {
			replacement, ok = s.spawnTarget(id, serial, seaCoast.Radio.X, seaCoast.Radio.Z, s.t, active)
		}
		if !ok {
			return false
		}
		s.objectiveSerial = serial
		s.people[i] = replacement
		delete(s.found, target.ID)
		s.rescued++
		if s.rescued%activeObjectives == 0 {
			s.round++
			s.roundAt = s.t
		}
		return true
	}
	return false
}

func (s *seaRoom) replaceRing(id int, focusX, focusZ float64) bool {
	for i, ring := range s.rings {
		if ring.ID != id {
			continue
		}
		serial := s.objectiveSerial + 1
		active := s.activeObjectivePoints(0, id)
		replacement, ok := s.spawnRing(id, serial, focusX, focusZ, active)
		if !ok {
			replacement, ok = s.spawnRing(id, serial, seaCoast.Radio.X, seaCoast.Radio.Z, active)
		}
		if !ok {
			return false
		}
		s.objectiveSerial = serial
		s.rings[i] = replacement
		s.ringsCollected++
		return true
	}
	return false
}

func (s *seaRoom) resetObjectives() {
	s.people = make([]seaTarget, 0, activeObjectives)
	s.rings = make([]seaObjectiveRing, 0, activeObjectives)
	s.objectiveSerial = 0
	for id := 1; id <= activeObjectives; id++ {
		s.objectiveSerial++
		target, ok := s.spawnTarget(id, s.objectiveSerial, seaCoast.Radio.X, seaCoast.Radio.Z, s.t, s.activeObjectivePoints(0, 0))
		if !ok {
			panic("geen vrije plaats voor de reddingsdoelen")
		}
		s.people = append(s.people, target)
	}
	for id := 1; id <= activeObjectives; id++ {
		s.objectiveSerial++
		ring, ok := s.spawnRing(id, s.objectiveSerial, seaCoast.Radio.X, seaCoast.Radio.Z, s.activeObjectivePoints(0, 0))
		if !ok {
			panic("geen vrije plaats voor de hoepels")
		}
		s.rings = append(s.rings, ring)
	}
}
