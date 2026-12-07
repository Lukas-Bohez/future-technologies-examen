package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestZeeTweeHTTPClients(t *testing.T) {
	sea := newSea(time.Now())
	host := httptest.NewServer((&room{sea: sea, state: newFlight(64), clients: make(map[chan []byte]bool)}).handler())
	defer host.Close()
	pilot := &http.Client{}
	viewer := &http.Client{}
	api := host.URL + "/api/sea"
	command := func(client *http.Client, body string, status int) {
		t.Helper()
		res, err := client.Post(api, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != status {
			t.Fatalf("status %d voor %s", res.StatusCode, body)
		}
	}
	read := func(client *http.Client, id string) seaState {
		t.Helper()
		q, err := http.NewRequest(http.MethodGet, api, nil)
		if err != nil {
			t.Fatal(err)
		}
		q.Header.Set("X-Getij-Client", id)
		res, err := client.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var f seaState
		if err = json.NewDecoder(res.Body).Decode(&f); err != nil {
			t.Fatal(err)
		}
		return f
	}
	command(pilot, `{"client":"testpiloot","action":"reset","n":1000,"revision":0}`, 200)
	command(pilot, `{"client":"testpiloot","action":"start","revision":1}`, 200)
	if f := read(viewer, "testkijker"); f.Mode != "dek" || f.N != 1000 || len(f.Peers) != 1 || f.Peers[0].Mode != "vlucht" {
		t.Fatal(f)
	}
	command(viewer, `{"client":"testkijker","action":"input","x":1,"revision":1}`, 409)
	command(viewer, `{"client":"testkijker","action":"start","revision":1}`, 200)
	command(viewer, `{"client":"testkijker","action":"input","x":-1,"revision":1}`, 200)
	command(pilot, `{"client":"testpiloot","action":"input","x":1,"revision":1}`, 200)
	if f := read(viewer, "testkijker"); f.Mode != "vlucht" || len(f.Peers) != 1 || f.Slot == f.Peers[0].Slot {
		t.Fatal("beide spelers hebben een eigen drone", f)
	}
	before := read(viewer, "testkijker")
	target := before.Targets[0]
	sea.Lock()
	sea.pilots["testpiloot"].X, sea.pilots["testpiloot"].Y, sea.pilots["testpiloot"].Z = 0, 22, 0
	sea.people[0] = seaTarget{ID: target.ID, Serial: target.Serial, X: 0, Z: 20, Top: 20, Kind: "strand"}
	sea.Unlock()
	photo := `{"client":"testpiloot","action":"photo","target":1,"targetSerial":` + strconv.FormatUint(uint64(target.Serial), 10) + `,"round":1,"aspect":1.7777778,"revision":1}`
	command(pilot, photo, 409)
	sea.Lock()
	sea.people[0].Z = 12
	sea.Unlock()
	command(pilot, photo, 200)
	if f := read(viewer, "testkijker"); len(f.Targets) != activeObjectives || f.Targets[0].Serial == target.Serial || f.Rescued != 1 {
		t.Fatal("gedeelde foto vervangt het doel niet", f)
	}
	// De toeschouwer loopt één revisie achter. Een reset die vóór de
	// noodstop is verstuurd, mag de inmiddels actieve stop niet opheffen.
	command(viewer, `{"client":"testkijker","action":"stop","revision":0}`, 200)
	command(pilot, `{"client":"testpiloot","action":"reset","n":1000,"revision":1}`, 409)
	command(viewer, `{"client":"testkijker","action":"stop","revision":0}`, 200)
	if f := read(pilot, "testpiloot"); f.Mode != "stil" || f.Revision != 2 || f.Peers[0].Mode != "stil" {
		t.Fatal("noodstop blijft niet vergrendeld", f)
	}
	command(pilot, `{"client":"testpiloot","action":"reset","n":1000,"revision":2}`, 200)
	if f := read(viewer, "testkijker"); f.Mode != "dek" || f.Revision != 3 || len(f.Peers) != 0 || len(f.Found) != 0 {
		t.Fatal("nieuwe oefening na bevestigde stop ontbreekt", f)
	}
}
