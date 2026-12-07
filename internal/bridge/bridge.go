// Package bridge laat een DJI-drone meedoen via een Android-app met de DJI Mobile SDK V5.
//
// DJI Mini-drones hebben geen open UDP-protocol zoals de Tello: enkel een app op de
// telefoon aan de zender (bv. RC-N1) kan ze sturen. Die app haalt hier commando's op
// en bevestigt ze. De commando's zijn dezelfde tekstcommando's als bij de Tello
// ("command", "takeoff", "land", "emergency", "rc lr fb ud yaw"), zodat dezelfde
// piloot met dezelfde veiligheidspoort beide drones bedient.
package bridge

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

// Cmd is één opdracht voor de app. Seq loopt op; de app bevestigt met dezelfde Seq.
type Cmd struct {
	Seq            int    `json:"seq"`
	Cmd            string `json:"cmd"`
	NeedAck        bool   `json:"need_ack"`
	DeadlineUnixMS int64  `json:"deadline_unix_ms,omitempty"`
	dispatchBy     time.Time
}

// ErrNoReply: de app bevestigde niet op tijd (telefoon weg, app gesloten, ...).
var ErrNoReply = errors.New("geen antwoord van de DJI-app")
var errSuperseded = errors.New("opdracht ingetrokken vóór verzending")
var errClosed = errors.New("DJI-brug gesloten")

// Wachttijden voor het proefprotocol. De bevestiging van een al afgeleverd
// commando mag langer duren dan de tijd waarin het in de wachtrij mag staan.
const maxTakeoffQueueAge = 2 * time.Second
const maxStickQueueAge = 500 * time.Millisecond

// Bridge implementeert tello.Link: de piloot merkt niet of er een Tello of een DJI aan hangt.
type Bridge struct {
	mu       sync.Mutex
	seq      int
	pending  []Cmd
	acks     map[int]chan string
	wake     chan struct{}
	lastPoll time.Time
	closed   bool
}

func New() *Bridge {
	return &Bridge{acks: make(map[int]chan string), wake: make(chan struct{})}
}

// push zet een commando in de wachtrij. Een noodstop gaat vooraan en wist wat er nog
// wachtte; een nieuwe rc vervangt een oude rc (enkel de laatste stickstand telt).
func (b *Bridge) push(cmd string, needAck bool) (int, chan string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return 0, nil, errClosed
	}
	b.seq++
	c := Cmd{Seq: b.seq, Cmd: cmd, NeedAck: needAck}
	var ack chan string
	if needAck {
		ack = make(chan string, 1)
		b.acks[c.Seq] = ack
	}
	switch {
	case cmd == "emergency":
		b.discard(func(Cmd) bool { return true })
	case cmd == "land":
		b.discard(func(p Cmd) bool { return p.Cmd == "takeoff" || p.Cmd == "land" || strings.HasPrefix(p.Cmd, "rc ") })
	case cmd == "takeoff":
		c.setDispatchDeadline(maxTakeoffQueueAge)
	case strings.HasPrefix(cmd, "rc "):
		c.setDispatchDeadline(maxStickQueueAge)
		b.discard(func(p Cmd) bool { return strings.HasPrefix(p.Cmd, "rc ") })
	}
	b.pending = append(b.pending, c)
	close(b.wake)
	b.wake = make(chan struct{})
	return c.Seq, ack, nil
}

func (c *Cmd) setDispatchDeadline(maxAge time.Duration) {
	c.dispatchBy = time.Now().Add(maxAge)
	c.DeadlineUnixMS = c.dispatchBy.UnixMilli()
}

// discard roept de brug aan onder b.mu. Alleen nog niet afgeleverde opdrachten
// kunnen worden ingetrokken. Geef wachtende aanvragers meteen een fout terug.
func (b *Bridge) discard(remove func(Cmd) bool) {
	out := b.pending[:0]
	for _, c := range b.pending {
		if !remove(c) {
			out = append(out, c)
		} else if ack, ok := b.acks[c.Seq]; ok {
			delete(b.acks, c.Seq)
			close(ack)
		}
	}
	clear(b.pending[len(out):])
	b.pending = out
}

// Command zet het commando klaar en wacht op de bevestiging van de app. De guard van de
// piloot controleert onder zijn eigen slot of het commando nog mag (zoals bij de UDP-link).
func (b *Bridge) Command(cmd string, timeout time.Duration, guard func(send func() error) error) (string, error) {
	var seq int
	var ack chan string
	send := func() error {
		var err error
		seq, ack, err = b.push(cmd, true)
		return err
	}
	var err error
	if guard == nil {
		err = send()
	} else {
		err = guard(send)
	}
	if err != nil {
		return "", err
	}
	if ack == nil {
		return "", errors.New("guard verstuurde niets")
	}
	select {
	case r, ok := <-ack:
		if !ok {
			return "", errSuperseded
		}
		return r, nil
	case <-time.After(timeout):
		b.mu.Lock()
		delete(b.acks, seq)
		b.discard(func(p Cmd) bool { return p.Seq == seq })
		b.mu.Unlock()
		return "", ErrNoReply
	}
}

// Fire stuurt zonder te wachten.
func (b *Bridge) Fire(cmd string) error {
	_, _, err := b.push(cmd, false)
	return err
}

func (b *Bridge) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil
	}
	b.closed = true
	b.pending = nil
	for seq, ack := range b.acks {
		delete(b.acks, seq)
		close(ack)
	}
	close(b.wake)
	return nil
}

// Poll geeft de wachtende commando's aan de app en wist ze. Is er niets, dan wacht
// Poll tot wait voorbij is (long polling): zo komt een noodstop binnen milliseconden aan.
func (b *Bridge) Poll(now time.Time, wait time.Duration) []Cmd {
	return b.PollContext(context.Background(), now, wait)
}

// PollContext stopt ook als de app ophangt (ctx klaar). Dan blijven de commando's in de
// wachtrij staan voor de volgende poging, in plaats van verloren te gaan.
func (b *Bridge) PollContext(ctx context.Context, now time.Time, wait time.Duration) []Cmd {
	start := time.Now()
	deadline := time.After(wait)
	for {
		b.mu.Lock()
		current := now.Add(time.Since(start))
		b.lastPoll = current
		b.discard(func(c Cmd) bool { return !c.dispatchBy.IsZero() && !current.Before(c.dispatchBy) })
		if len(b.pending) > 0 {
			out := b.pending
			b.pending = nil
			b.mu.Unlock()
			return out
		}
		if b.closed {
			b.mu.Unlock()
			return []Cmd{}
		}
		wake := b.wake
		b.mu.Unlock()
		select {
		case <-wake:
		case <-deadline:
			return []Cmd{}
		case <-ctx.Done():
			return []Cmd{}
		}
	}
}

// Ack verwerkt het antwoord van de app ("ok" of "error ...").
func (b *Bridge) Ack(seq int, reply string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	ack, ok := b.acks[seq]
	if !ok {
		return false
	}
	delete(b.acks, seq)
	ack <- strings.TrimSpace(reply)
	return true
}

// LastPoll: wanneer de app het laatst langskwam. Handig om te tonen of de telefoon verbonden is.
func (b *Bridge) LastPoll() time.Time {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.lastPoll
}
