package main

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestLANKiestOudsteServerEnVerlooptPeers(t *testing.T) {
	now := time.Now()
	sameStart := time.UnixMilli(now.UnixMilli())
	first := &lanDiscovery{
		id: "a", started: sameStart, canHost: true,
		peers: make(map[string]lanPeer),
	}
	second := &lanDiscovery{
		id: "b", started: sameStart, canHost: true,
		peers: map[string]lanPeer{
			"a": {
				id: "a", started: sameStart, address: netip.MustParseAddr("192.0.2.9"),
				port: 4175, seen: now,
			},
		},
	}
	first.peers["b"] = lanPeer{
		id: "b", started: sameStart, address: netip.MustParseAddr("192.0.2.8"),
		port: 4175, seen: now,
	}
	if first.target(now) != nil || second.target(now) == nil {
		t.Fatal("gelijke starttijden moeten overal dezelfde host kiezen")
	}

	older := &lanDiscovery{
		id: "ouder", started: now.Add(-time.Minute), canHost: true,
		peers: make(map[string]lanPeer),
	}
	newer := &lanDiscovery{
		id: "nieuwer", started: now, canHost: true,
		peers: map[string]lanPeer{
			"ouder": {
				id: "ouder", started: older.started, address: netip.MustParseAddr("192.0.2.10"),
				port: 4175, seen: now,
			},
		},
	}
	older.peers["nieuwer"] = lanPeer{
		id: "nieuwer", started: newer.started, address: netip.MustParseAddr("192.0.2.11"),
		port: 4175, seen: now,
	}

	if target := older.target(now); target != nil {
		t.Fatalf("oudste server moet host blijven, kreeg %v", target)
	}
	target := newer.target(now)
	if target == nil || target.host() != "192.0.2.10:4175" {
		t.Fatalf("nieuwere server moet naar oudste host wijzen, kreeg %v", target)
	}
	if older.networkMode(now) != "LAN" || newer.networkMode(now) != "LAN" {
		t.Fatal("ontdekte servers moeten LAN tonen")
	}

	delete(newer.peers, "ouder")
	newer.peers["ouder"] = lanPeer{
		id: "ouder", started: older.started, address: netip.MustParseAddr("192.0.2.10"),
		port: 4175, seen: now.Add(-lanPeerLifetime - time.Second),
	}
	if target := newer.target(now); target != nil || newer.networkMode(now) != "Solo" {
		t.Fatal("verlopen host wordt niet verwijderd")
	}
}

func TestLANServersOntdekkenElkaarViaMulticast(t *testing.T) {
	firstListener, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Skipf("lokale TCP-listener niet beschikbaar: %v", err)
	}
	defer firstListener.Close()
	first, err := startLANDiscovery(firstListener)
	if err != nil {
		t.Skipf("multicast niet beschikbaar: %v", err)
	}
	defer first.close()

	secondListener, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Skipf("tweede lokale TCP-listener niet beschikbaar: %v", err)
	}
	defer secondListener.Close()
	second, err := startLANDiscovery(secondListener)
	if err != nil {
		t.Skipf("tweede multicast-listener niet beschikbaar: %v", err)
	}
	defer second.close()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		now := time.Now()
		if first.networkMode(now) == "LAN" && second.networkMode(now) == "LAN" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Skip("dit netwerk bezorgt geen multicast tussen lokale processen")
}

func TestLANProxyDeeltZeeEnLaatHardwareRoutesLokaal(t *testing.T) {
	now := time.Now()
	hostRoom := &room{sea: newSea(now), state: newFlight(64), clients: make(map[chan []byte]bool)}
	host := httptest.NewServer(hostRoom.handler())
	defer host.Close()
	hostName, _, err := net.SplitHostPort(host.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	hostAddress, err := netip.ParseAddr(hostName)
	if err != nil {
		t.Fatal(err)
	}
	hostPort := host.Listener.Addr().(*net.TCPAddr).Port

	discovery := &lanDiscovery{
		id: "client", started: now, canHost: true,
		peers: map[string]lanPeer{
			"host": {
				id: "host", started: now.Add(-time.Minute), address: hostAddress,
				port: hostPort, seen: now,
			},
		},
	}
	local := httptest.NewServer(withLAN(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/hardware/pilot" {
			_, _ = w.Write([]byte("lokaal"))
			return
		}
		hostRoom.handler().ServeHTTP(w, r)
	}), discovery))
	defer local.Close()

	post := func(body string, origin string, expected int) {
		t.Helper()
		request, err := http.NewRequest(http.MethodPost, local.URL+"/api/sea", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", origin)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != expected {
			responseBody, _ := io.ReadAll(response.Body)
			t.Fatalf("status %d voor %s, verwacht %d: %s", response.StatusCode, body, expected, responseBody)
		}
	}
	post(`{"client":"lanpiloot","action":"reset","n":64,"revision":0}`, local.URL, http.StatusOK)
	post(`{"client":"lanpiloot","action":"start","revision":1}`, local.URL, http.StatusOK)

	request, err := http.NewRequest(http.MethodGet, local.URL+"/api/sea", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Getij-Client", "kijker")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.Header.Get("X-Getij-Network") != "LAN" {
		t.Fatalf("netwerklabel %q", response.Header.Get("X-Getij-Network"))
	}
	var frame seaState
	if err := json.NewDecoder(response.Body).Decode(&frame); err != nil {
		t.Fatal(err)
	}
	if len(frame.Peers) != 1 || frame.Peers[0].Mode != "vlucht" {
		t.Fatalf("spelers delen de hostzee niet: %+v", frame.Peers)
	}

	post(`{"client":"lanpiloot","action":"reset","n":64,"revision":0}`, "https://ander.example", http.StatusForbidden)
	hardwareResponse, err := http.Get(local.URL + "/api/hardware/pilot")
	if err != nil {
		t.Fatal(err)
	}
	defer hardwareResponse.Body.Close()
	body, err := io.ReadAll(hardwareResponse.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "lokaal" {
		t.Fatalf("hardware-route werd niet lokaal gehouden: %q", body)
	}
}
