package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	sea.Lock()
	sea.pilots["testpiloot"].Y = 7
	sea.Unlock()
	command(pilot, `{"client":"testpiloot","action":"photo","target":1,"round":1,"revision":1}`, 200)
	if f := read(viewer, "testkijker"); len(f.Found) != 1 || f.Found[0] != 1 || f.Rescued != 1 {
		t.Fatal("foto ontbreekt bij tweede piloot", f)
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
