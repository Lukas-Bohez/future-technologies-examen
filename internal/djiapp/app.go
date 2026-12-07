// Package djiapp is de referentie voor de Android-app aan de DJI-zender: dezelfde lus,
// dezelfde controles, maar in Go en met een gesimuleerd toestel. Zo kun je de volledige
// DJI-route repeteren zonder telefoon of drone, en is er een geteste voorbeeldlogica
// om naar Kotlin met MSDK V5 over te zetten (zie docs/dji-bridge.md).
package djiapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Aircraft is wat de app van het toestel nodig heeft. In de echte app zit hier MSDK V5 achter.
type Aircraft interface {
	Connected() bool
	Battery() int
	Height() float64
	Takeoff() error
	Land() error
	// StopMotors mag weigeren (DJI laat dat in de lucht vaak niet toe).
	StopMotors() error
	// Sticks krijgt waarden -100..100.
	Sticks(lr, fb, ud, yaw int) error
}

// Cmd volgt bridge.Cmd zoals die over de lijn gaat.
type Cmd struct {
	Seq            int    `json:"seq"`
	Cmd            string `json:"cmd"`
	NeedAck        bool   `json:"need_ack"`
	DeadlineUnixMS int64  `json:"deadline_unix_ms,omitempty"`
}

// App praat met de Go-server.
type App struct {
	Server string // bv. http://192.168.1.10:4175
	Token  string
	Craft  Aircraft
	Client *http.Client
	Now    func() time.Time
	// Log krijgt een regel per uitgevoerd commando.
	Log func(string)
}

func (a *App) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

func (a *App) logf(format string, args ...any) {
	if a.Log != nil {
		a.Log(fmt.Sprintf(format, args...))
	}
}

func (a *App) do(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(a.Server, "/")+path, &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.Token)
	req.Header.Set("Content-Type", "application/json")
	c := a.Client
	if c == nil {
		c = http.DefaultClient
	}
	return c.Do(req)
}

// SendTelemetry stuurt batterij en hoogte. Bij geen verbinding met het toestel: niets
// sturen, zodat de server na 2 s zelf "onbekend" meldt en een vliegende drone landt.
func (a *App) SendTelemetry(ctx context.Context) error {
	if !a.Craft.Connected() {
		return errors.New("toestel niet gekoppeld")
	}
	resp, err := a.do(ctx, http.MethodPost, "/api/hardware/dji/telemetry",
		map[string]any{"battery_percent": a.Craft.Battery(), "height_m": a.Craft.Height()})
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("telemetrie: %s", resp.Status)
	}
	return nil
}

// Poll haalt commando's op (long polling).
func (a *App) Poll(ctx context.Context, wait time.Duration) ([]Cmd, error) {
	resp, err := a.do(ctx, http.MethodGet, "/api/hardware/dji/commands?wait_ms="+strconv.Itoa(int(wait.Milliseconds())), nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("commando's: %s", resp.Status)
	}
	var cmds []Cmd
	return cmds, json.NewDecoder(resp.Body).Decode(&cmds)
}

// Execute voert één commando uit en geeft het antwoord terug ("ok" of "error ...").
// Een leeg antwoord betekent: niets terugsturen (rc zonder bevestiging).
func (a *App) Execute(c Cmd) string {
	// Opstijgen en sturen hebben een deadline. Te laat of geen deadline: overslaan.
	if isMovement(c) {
		if c.DeadlineUnixMS == 0 || a.now().UnixMilli() >= c.DeadlineUnixMS {
			a.logf("#%d %s overgeslagen: deadline verstreken", c.Seq, c.Cmd)
			return ack(c, "error deadline verstreken")
		}
	}
	if c.Cmd != "emergency" && !a.Craft.Connected() {
		return ack(c, "error toestel niet gekoppeld")
	}
	var err error
	switch {
	case c.Cmd == "command":
		// Enkel nagaan of het toestel er is.
	case c.Cmd == "takeoff":
		err = a.Craft.Takeoff()
	case c.Cmd == "land":
		err = a.Craft.Land()
	case c.Cmd == "emergency":
		if err = a.Craft.StopMotors(); err != nil {
			// Motorstop geweigerd: dan minstens meteen landen, en dat melden.
			landErr := a.Craft.Land()
			a.logf("#%d motorstop geweigerd (%v), landing gevraagd (%v)", c.Seq, err, landErr)
			if landErr != nil {
				return ack(c, "error motorstop en landing geweigerd")
			}
			return ack(c, "error motorstop geweigerd, landing gestart")
		}
	case strings.HasPrefix(c.Cmd, "rc "):
		var v [4]int
		if _, perr := fmt.Sscanf(c.Cmd, "rc %d %d %d %d", &v[0], &v[1], &v[2], &v[3]); perr != nil {
			return ack(c, "error ongeldige rc")
		}
		for i := range v {
			v[i] = max(-100, min(100, v[i]))
		}
		err = a.Craft.Sticks(v[0], v[1], v[2], v[3])
	default:
		return ack(c, "error onbekend commando")
	}
	if err != nil {
		a.logf("#%d %s: %v", c.Seq, c.Cmd, err)
		return ack(c, "error "+err.Error())
	}
	a.logf("#%d %s: ok", c.Seq, c.Cmd)
	return ack(c, "ok")
}

func isMovement(c Cmd) bool {
	return c.Cmd == "takeoff" || strings.HasPrefix(c.Cmd, "rc ")
}

func ack(c Cmd, reply string) string {
	if !c.NeedAck {
		return ""
	}
	return reply
}

// Ack bevestigt een commando. 410 betekent: al verlopen op de server, niets meer aan te doen.
func (a *App) Ack(ctx context.Context, seq int, reply string) error {
	resp, err := a.do(ctx, http.MethodPost, "/api/hardware/dji/ack", map[string]any{"seq": seq, "reply": reply})
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusGone {
		return fmt.Errorf("ack: %s", resp.Status)
	}
	return nil
}

// Run draait de twee lussen van de app tot ctx stopt: telemetrie aan 5 Hz en commando's ophalen.
func (a *App) Run(ctx context.Context) error {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		t := time.NewTicker(200 * time.Millisecond)
		defer t.Stop()
		for {
			if err := a.SendTelemetry(ctx); err != nil && ctx.Err() == nil {
				a.logf("telemetrie: %v", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	defer wg.Wait()
	const controlTimeout = 2 * time.Second
	var lastPoll, nextLandingAttempt time.Time
	controlLost, landingAccepted := false, false
	for ctx.Err() == nil {
		pollCtx, cancel := context.WithTimeout(ctx, time.Second)
		cmds, err := a.Poll(pollCtx, 500*time.Millisecond)
		cancel()
		if ctx.Err() != nil {
			break
		}
		now := a.now()
		if !controlLost && !lastPoll.IsZero() && now.Sub(lastPoll) >= controlTimeout {
			controlLost = true
			a.logf("serververbinding weg: besturing vergrendeld")
		}
		if controlLost && !landingAccepted && a.Craft.Connected() && !now.Before(nextLandingAttempt) {
			nextLandingAttempt = now.Add(time.Second)
			if landingErr := a.Craft.Land(); landingErr == nil {
				landingAccepted = true
				a.logf("lokale landingsaanvraag aanvaard")
			} else {
				a.logf("lokale landing geweigerd: %v", landingErr)
			}
		}
		if err != nil {
			a.logf("ophalen: %v", err)
			select {
			case <-ctx.Done():
			case <-time.After(250 * time.Millisecond):
			}
			continue
		}
		lastPoll = now
		for _, c := range cmds {
			var reply string
			if controlLost && isMovement(c) {
				reply = ack(c, "error besturing vergrendeld na verbindingsverlies")
			} else {
				reply = a.Execute(c)
			}
			if reply != "" {
				ackCtx, cancelAck := context.WithTimeout(ctx, time.Second)
				err := a.Ack(ackCtx, c.Seq, reply)
				cancelAck()
				if err != nil && ctx.Err() == nil {
					a.logf("ack #%d: %v", c.Seq, err)
				}
			}
		}
	}
	return ctx.Err()
}
