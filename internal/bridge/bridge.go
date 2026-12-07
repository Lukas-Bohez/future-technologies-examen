// Package bridge laat een DJI-drone meedoen via een Android-app met de DJI Mobile SDK V5.
//
// DJI Mini-drones hebben geen open UDP-protocol zoals de Tello: enkel een app op de
// telefoon aan de zender (bv. RC-N1) kan ze sturen. Die app haalt hier commando's op
// en bevestigt ze. De commando's zijn dezelfde tekstcommando's als bij de Tello
// ("command", "takeoff", "land", "emergency", "rc lr fb ud yaw"), zodat dezelfde
// piloot met dezelfde veiligheidspoort beide drones bedient.
package bridge

import (
	"errors"
	"strings"
	"sync"
	"time"
)

// Cmd is één opdracht voor de app. Seq loopt op; de app bevestigt met dezelfde Seq.
type Cmd struct {
	Seq     int    `json:"seq"`
	Cmd     string `json:"cmd"`
	NeedAck bool   `json:"need_ack"`
}

// ErrNoReply: de app bevestigde niet op tijd (telefoon weg, app gesloten, ...).
var ErrNoReply = errors.New("geen antwoord van de DJI-app")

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
func (b *Bridge) push(cmd string, needAck bool) (int, chan string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.seq++
	c := Cmd{Seq: b.seq, Cmd: cmd, NeedAck: needAck}
	var ack chan string
	if needAck {
		ack = make(chan string, 1)
		b.acks[c.Seq] = ack
	}
	switch {
	case cmd == "emergency":
		b.pending = append([]Cmd{c}, keep(b.pending, func(p Cmd) bool { return p.Cmd == "emergency" })...)
	case strings.HasPrefix(cmd, "rc "):
		b.pending = append(keep(b.pending, func(p Cmd) bool { return !strings.HasPrefix(p.Cmd, "rc ") }), c)
	default:
		b.pending = append(b.pending, c)
	}
	close(b.wake)
	b.wake = make(chan struct{})
	return c.Seq, ack
}

func keep(cmds []Cmd, ok func(Cmd) bool) []Cmd {
	out := cmds[:0:0]
	for _, c := range cmds {
		if ok(c) {
			out = append(out, c)
		}
	}
	return out
}

// Command zet het commando klaar en wacht op de bevestiging van de app. De guard van de
// piloot controleert onder zijn eigen slot of het commando nog mag (zoals bij de UDP-link).
func (b *Bridge) Command(cmd string, timeout time.Duration, guard func(send func() error) error) (string, error) {
	var seq int
	var ack chan string
	send := func() error {
		seq, ack = b.push(cmd, true)
		return nil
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
	case r := <-ack:
		return r, nil
	case <-time.After(timeout):
		b.mu.Lock()
		delete(b.acks, seq)
		b.pending = keep(b.pending, func(p Cmd) bool { return p.Seq != seq })
		b.mu.Unlock()
		return "", ErrNoReply
	}
}

// Fire stuurt zonder te wachten.
func (b *Bridge) Fire(cmd string) error {
	b.push(cmd, false)
	return nil
}

func (b *Bridge) Close() error {
	b.mu.Lock()
	b.closed = true
	b.mu.Unlock()
	return nil
}

// Poll geeft de wachtende commando's aan de app en wist ze. Is er niets, dan wacht
// Poll tot wait voorbij is (long polling): zo komt een noodstop binnen milliseconden aan.
func (b *Bridge) Poll(now time.Time, wait time.Duration) []Cmd {
	deadline := time.After(wait)
	for {
		b.mu.Lock()
		b.lastPoll = now
		if len(b.pending) > 0 || b.closed {
			out := b.pending
			b.pending = nil
			b.mu.Unlock()
			return out
		}
		wake := b.wake
		b.mu.Unlock()
		select {
		case <-wake:
		case <-deadline:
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
