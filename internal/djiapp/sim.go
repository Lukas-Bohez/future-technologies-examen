package djiapp

import (
	"errors"
	"sync"
	"time"
)

// SimCraft is een eenvoudige DJI Mini op tafel: opstijgen naar 1,2 m, sticks bewegen de
// hoogte, de batterij loopt leeg tijdens het vliegen. Geen fysica: enkel om de route te testen.
type SimCraft struct {
	mu sync.Mutex
	// RefuseMotorStop bootst een DJI na die een motorstop in de lucht weigert.
	RefuseMotorStop bool
	Disconnected    bool
	battery         float64
	height          float64
	climb           float64 // m/s uit de laatste stickstand
	flying          bool
	last            time.Time
	now             func() time.Time
}

func NewSimCraft(battery int, now func() time.Time) *SimCraft {
	if now == nil {
		now = time.Now
	}
	return &SimCraft{battery: float64(battery), now: now, last: now()}
}

// step brengt hoogte en batterij bij tot nu.
func (s *SimCraft) step() {
	t := s.now()
	dt := t.Sub(s.last).Seconds()
	s.last = t
	if !s.flying || dt <= 0 {
		return
	}
	s.height = max(0, s.height+s.climb*dt)
	s.battery = max(0, s.battery-dt*0.06) // ~28 min vliegen
}

// SetDisconnected bootst een telefoon na die het toestel kwijt is (of terugvindt).
func (s *SimCraft) SetDisconnected(off bool) {
	s.mu.Lock()
	s.Disconnected = off
	s.mu.Unlock()
}

func (s *SimCraft) Connected() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.Disconnected
}

func (s *SimCraft) Battery() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.step()
	return int(s.battery)
}

func (s *SimCraft) Height() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.step()
	return s.height
}

func (s *SimCraft) Takeoff() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.step()
	if s.flying {
		return errors.New("vliegt al")
	}
	s.flying, s.height, s.climb = true, 1.2, 0
	return nil
}

func (s *SimCraft) Land() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.step()
	s.flying, s.height, s.climb = false, 0, 0
	return nil
}

func (s *SimCraft) StopMotors() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.step()
	if s.flying && s.RefuseMotorStop {
		return errors.New("motorstop in de lucht niet toegelaten")
	}
	s.flying, s.height, s.climb = false, 0, 0
	return nil
}

func (s *SimCraft) Sticks(lr, fb, ud, yaw int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.step()
	if !s.flying {
		return errors.New("vliegt niet")
	}
	s.climb = float64(ud) / 100 * 2 // volle stick = 2 m/s
	return nil
}
