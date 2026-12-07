package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestZeeTweeHTTPClients(t *testing.T) {
	host := httptest.NewServer((&room{state: newFlight(64), clients: make(map[chan []byte]bool)}).handler())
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
	read := func(client *http.Client) seaState {
		t.Helper()
		res, err := client.Get(api)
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
	if f := read(viewer); f.Mode != "vlucht" || f.N != 1000 {
		t.Fatal(f)
	}
	command(viewer, `{"client":"testkijker","action":"input","x":1,"revision":1}`, 409)
	// De toeschouwer loopt één revisie achter. Een reset die vóór de
	// noodstop is verstuurd, mag de inmiddels actieve stop niet opheffen.
	command(viewer, `{"client":"testkijker","action":"stop","revision":0}`, 200)
	command(pilot, `{"client":"testpiloot","action":"reset","n":1000,"revision":1}`, 409)
	command(viewer, `{"client":"testkijker","action":"stop","revision":0}`, 200)
	if f := read(pilot); f.Mode != "stil" || f.Revision != 2 {
		t.Fatal("noodstop blijft niet vergrendeld", f)
	}
	command(pilot, `{"client":"testpiloot","action":"reset","n":1000,"revision":2}`, 200)
	if f := read(viewer); f.Mode != "dek" || f.Revision != 3 {
		t.Fatal("nieuwe oefening na bevestigde stop ontbreekt", f)
	}
}
