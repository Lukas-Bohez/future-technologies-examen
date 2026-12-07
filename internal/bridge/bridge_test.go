package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"boswacht/internal/tello"
)

func TestCommandWachtOpBevestiging(t *testing.T) {
	b := New()
	done := make(chan string)
	go func() {
		r, err := b.Command("takeoff", time.Second, nil)
		if err != nil {
			t.Error(err)
		}
		done <- r
	}()
	cmds := b.Poll(time.Now(), time.Second)
	if len(cmds) != 1 || cmds[0].Cmd != "takeoff" || !cmds[0].NeedAck {
		t.Fatalf("%+v", cmds)
	}
	if !b.Ack(cmds[0].Seq, "ok") {
		t.Fatal("ack niet aanvaard")
	}
	if r := <-done; r != "ok" {
		t.Fatalf("antwoord %q", r)
	}
	if b.Ack(cmds[0].Seq, "ok") {
		t.Fatal("dubbele ack mag niet tellen")
	}
}

func TestGeenAntwoordIsFout(t *testing.T) {
	b := New()
	if _, err := b.Command("command", 20*time.Millisecond, nil); err != ErrNoReply {
		t.Fatalf("verwacht ErrNoReply, kreeg %v", err)
	}
	// Een vervallen commando wordt niet meer uitgevoerd.
	if cmds := b.Poll(time.Now(), 10*time.Millisecond); len(cmds) != 0 {
		t.Fatalf("vervallen commando bleef staan: %+v", cmds)
	}
}

func TestNoodstopGaatVoorEnWistDeRest(t *testing.T) {
	b := New()
	b.Fire("rc 10 0 0 0")
	b.Fire("land")
	b.Fire("emergency")
	cmds := b.Poll(time.Now(), time.Second)
	if cmds[0].Cmd != "emergency" {
		t.Fatalf("noodstop niet eerst: %+v", cmds)
	}
}

func TestEnkelDeLaatsteStickstandTelt(t *testing.T) {
	b := New()
	for _, c := range []string{"rc 1 0 0 0", "rc 2 0 0 0", "rc 3 0 0 0"} {
		b.Fire(c)
	}
	cmds := b.Poll(time.Now(), time.Second)
	if len(cmds) != 1 || cmds[0].Cmd != "rc 3 0 0 0" {
		t.Fatalf("%+v", cmds)
	}
}

func TestLongPollWordtWakkerBijNoodstop(t *testing.T) {
	b := New()
	start := time.Now()
	go func() {
		time.Sleep(20 * time.Millisecond)
		b.Fire("emergency")
	}()
	cmds := b.Poll(time.Now(), 5*time.Second)
	if len(cmds) != 1 || cmds[0].Cmd != "emergency" {
		t.Fatalf("%+v", cmds)
	}
	if time.Since(start) > time.Second {
		t.Fatal("noodstop kwam te laat aan")
	}
}

func TestGuardKanWeigeren(t *testing.T) {
	b := New()
	if _, err := b.Command("takeoff", time.Second, func(func() error) error { return errors.New("noodstop") }); err == nil {
		t.Fatal("guard weigerde, dus fout verwacht")
	}
	if cmds := b.Poll(time.Now(), 10*time.Millisecond); len(cmds) != 0 {
		t.Fatalf("geweigerd commando mocht de app niet bereiken: %+v", cmds)
	}
}

func TestVerbindingTerugGeeftGeenOudeVluchtcommando(t *testing.T) {
	b := New()
	if err := b.Fire("rc 10 0 0 0"); err != nil {
		t.Fatal(err)
	}
	if err := b.Fire("takeoff"); err != nil {
		t.Fatal(err)
	}
	if got := b.Poll(time.Now().Add(3*time.Second), 0); len(got) != 0 {
		t.Fatalf("oude opdrachten na herstel: %+v", got)
	}
}

func TestVluchtcommandoGeeftAppEenUitvoeringsdeadline(t *testing.T) {
	b := New()
	start := time.Now()
	for _, cmd := range []string{"takeoff", "rc 10 0 0 0"} {
		if err := b.Fire(cmd); err != nil {
			t.Fatal(err)
		}
	}
	pulled := b.Poll(time.Now(), 0)
	wire, err := json.Marshal(pulled)
	if err != nil {
		t.Fatal(err)
	}
	var decoded []Cmd
	if err := json.Unmarshal(wire, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded) != 2 {
		t.Fatalf("verwacht twee commando's: %+v", decoded)
	}
	for i, maxAge := range []time.Duration{maxTakeoffQueueAge, maxStickQueueAge} {
		deadline := decoded[i].DeadlineUnixMS
		if deadline < start.Add(maxAge).UnixMilli() || deadline > time.Now().Add(maxAge).UnixMilli() {
			t.Fatalf("deadline voor %s ontbreekt of valt buiten bereik: %d", decoded[i].Cmd, deadline)
		}
	}
	if err := b.Fire("emergency"); err != nil {
		t.Fatal(err)
	}
	stop := b.Poll(time.Now().Add(10*time.Second), 0)
	if len(stop) != 1 || stop[0].Cmd != "emergency" || stop[0].DeadlineUnixMS != 0 {
		t.Fatalf("noodstop moet na herverbinden beschikbaar blijven: %+v", stop)
	}
}

func TestLandingTrektWachtendOpstijgenIn(t *testing.T) {
	b := New()
	queued, result := make(chan struct{}), make(chan error, 1)
	go func() {
		_, err := b.Command("takeoff", time.Hour, func(send func() error) error {
			err := send()
			close(queued)
			return err
		})
		result <- err
	}()
	select {
	case <-queued:
	case <-time.After(time.Second):
		t.Fatal("opstijgen staat niet klaar")
	}
	for _, cmd := range []string{"rc 10 0 0 0", "land", "land"} {
		if err := b.Fire(cmd); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case err := <-result:
		if !errors.Is(err, errSuperseded) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("de aanvrager wacht nog op een ingetrokken opdracht")
	}
	if got := b.Poll(time.Now(), 0); len(got) != 1 || got[0].Cmd != "land" {
		t.Fatalf("verwacht enkel de laatste landing: %+v", got)
	}
}

// Compile-time: de brug is een geldige verbinding voor de piloot.
var _ tello.Link = (*Bridge)(nil)

func TestAppHangtOpTijdensWachten(t *testing.T) {
	b := New()
	ctx, cancel := context.WithCancel(context.Background())
	start := time.Now()
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()
	if got := b.PollContext(ctx, time.Now(), 5*time.Second); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
	if time.Since(start) > time.Second {
		t.Fatal("wachten stopt niet als de app ophangt")
	}
	// Wat daarna klaargezet wordt, is niet verloren.
	b.Fire("land")
	if got := b.Poll(time.Now(), time.Second); len(got) != 1 || got[0].Cmd != "land" {
		t.Fatalf("%+v", got)
	}
}
