package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWebpaginas(t *testing.T) {
	r := room{}
	handler := r.handler()
	for _, route := range []struct{ path, contentType, body string }{
		{"/", "text/html", `url=./ocean.html`},
		{"/ocean.html", "text/html", `id="sea"`},
		{"/bos.html", "text/html", `url=./ocean.html`},
	} {
		t.Run(route.path, func(t *testing.T) {
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, route.path, nil))
			if res.Code != http.StatusOK || !strings.HasPrefix(res.Header().Get("Content-Type"), route.contentType) || !strings.Contains(res.Body.String(), route.body) {
				t.Fatalf("%s: status %d, Content-Type %q, verwacht %q in de respons", route.path, res.Code, res.Header().Get("Content-Type"), route.body)
			}
		})
	}
}

func TestStopAndFaults(t *testing.T) {
	for _, fault := range []string{"wind", "regen", "verbinding", "batterij", "verdwenen"} {
		r := room{state: newFlight(1000)}
		r.apply(action{Action: "stop"})
		if r.apply(action{Action: "start"}) {
			t.Fatal("start na noodstop")
		}
		r.apply(action{Action: "reset", Value: "1000"})
		r.apply(action{Action: "start"})
		r.state.tick(3)
		r.apply(action{Action: "fault", Value: fault})
		r.state.tick(.5)
		if fault == "verdwenen" {
			if r.state.Drones[0].Mode != "unknown" {
				t.Fatal("vermiste drone als bereikbaar geteld")
			}
		} else if r.state.Drones[0].Mode != "landing" {
			t.Fatal(fault)
		}
		r.apply(action{Action: "stop"})
		r.state.tick(6)
		for _, d := range r.state.Drones {
			if d.Mode != "unknown" && (d.Mode != "landed" || d.Altitude != 0) {
				t.Fatal("landing mislukt", d.ID)
			}
		}
	}
}
func TestTwoScreensShareStop(t *testing.T) {
	r := room{state: newFlight(16), clients: make(map[chan []byte]bool)}
	srv := httptest.NewServer(r.handler())
	defer srv.Close()
	readers := make([]*bufio.Scanner, 2)
	for i := range readers {
		res, err := http.Get(srv.URL + "/api/events")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		readers[i] = bufio.NewScanner(res.Body)
		readers[i].Buffer(make([]byte, 4096), 1<<20)
	}
	res, err := http.Post(srv.URL+"/api/action", "application/json", strings.NewReader(`{"action":"stop","revision":"0"}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 204 {
		t.Fatal(res.Status)
	}
	for _, s := range readers {
		seen := false
		for s.Scan() {
			line := s.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			var event struct {
				Clients int
				State   flight
			}
			if err := json.Unmarshal([]byte(line[6:]), &event); err != nil {
				t.Fatal(err)
			}
			if event.Clients == 2 && event.State.Stopped {
				seen = true
				break
			}
		}
		if !seen {
			t.Fatal("noodstop ontbreekt op scherm")
		}
	}
}
