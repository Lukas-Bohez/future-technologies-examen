package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	lanDiscoveryGroup = "239.255.42.99:4176"
	lanAnnouncementV  = 1
	lanAnnounceEvery  = 750 * time.Millisecond
	lanPeerLifetime   = 3 * time.Second
)

type lanAnnouncement struct {
	Version int
	ID      string
	Started int64
	Port    int
}

type lanPeer struct {
	id      string
	started time.Time
	address netip.Addr
	port    int
	seen    time.Time
}

type lanTarget struct {
	address netip.Addr
	port    int
}

func (t lanTarget) host() string {
	return net.JoinHostPort(t.address.String(), strconv.Itoa(t.port))
}

type lanDiscovery struct {
	mu       sync.Mutex
	id       string
	started  time.Time
	port     int
	canHost  bool
	peers    map[string]lanPeer
	conn     *net.UDPConn
	sendConn *net.UDPConn
	done     chan struct{}
	closeOne sync.Once
	warnOnce sync.Once
}

func startLANDiscovery(listener net.Listener) (*lanDiscovery, error) {
	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		return nil, fmt.Errorf("LAN-ontdekking vereist een TCP-listener")
	}
	var idBytes [16]byte
	if _, err := rand.Read(idBytes[:]); err != nil {
		return nil, fmt.Errorf("LAN-id maken: %w", err)
	}
	group, err := net.ResolveUDPAddr("udp4", lanDiscoveryGroup)
	if err != nil {
		return nil, fmt.Errorf("LAN-ontdekkingsadres: %w", err)
	}
	conn, err := net.ListenMulticastUDP("udp4", nil, group)
	if err != nil {
		return nil, fmt.Errorf("LAN-ontdekking starten: %w", err)
	}
	sendConn, err := net.DialUDP("udp4", nil, group)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("LAN-aankondiging starten: %w", err)
	}
	started := time.UnixMilli(time.Now().UnixMilli())
	d := &lanDiscovery{
		id:       hex.EncodeToString(idBytes[:]),
		started:  started,
		port:     addr.Port,
		canHost:  addr.IP == nil || addr.IP.IsUnspecified() || !addr.IP.IsLoopback(),
		peers:    make(map[string]lanPeer),
		conn:     conn,
		sendConn: sendConn,
		done:     make(chan struct{}),
	}
	go d.receive()
	go d.announce()
	return d, nil
}

func (d *lanDiscovery) announce() {
	send := func() {
		if !d.canHost {
			return
		}
		message, err := json.Marshal(lanAnnouncement{
			Version: lanAnnouncementV,
			ID:      d.id,
			Started: d.started.UnixMilli(),
			Port:    d.port,
		})
		if err == nil {
			_, err = d.sendConn.Write(message)
		}
		if err != nil {
			d.warnOnce.Do(func() { log.Printf("LAN-aankondiging versturen: %v", err) })
		}
	}
	send()
	ticker := time.NewTicker(lanAnnounceEvery)
	defer ticker.Stop()
	for {
		select {
		case <-d.done:
			return
		case <-ticker.C:
			send()
		}
	}
}

func (d *lanDiscovery) receive() {
	buffer := make([]byte, 512)
	for {
		n, from, err := d.conn.ReadFromUDP(buffer)
		if err != nil {
			select {
			case <-d.done:
				return
			default:
			}
			d.warnOnce.Do(func() { log.Printf("LAN-ontdekking ontvangen: %v", err) })
			return
		}
		var announcement lanAnnouncement
		if json.Unmarshal(buffer[:n], &announcement) != nil ||
			announcement.Version != lanAnnouncementV ||
			announcement.ID == "" ||
			announcement.Started <= 0 ||
			announcement.Port < 1 || announcement.Port > 65535 ||
			announcement.ID == d.id {
			continue
		}
		address, ok := netip.AddrFromSlice(from.IP)
		if !ok || address.IsUnspecified() || address.IsMulticast() {
			continue
		}
		d.mu.Lock()
		d.peers[announcement.ID] = lanPeer{
			id:      announcement.ID,
			started: time.UnixMilli(announcement.Started),
			address: address.Unmap(),
			port:    announcement.Port,
			seen:    time.Now(),
		}
		d.mu.Unlock()
	}
}

func (d *lanDiscovery) close() {
	d.closeOne.Do(func() {
		close(d.done)
		_ = d.conn.Close()
		_ = d.sendConn.Close()
	})
}

func (d *lanDiscovery) target(now time.Time) *lanTarget {
	d.mu.Lock()
	defer d.mu.Unlock()

	var best *lanPeer
	if d.canHost {
		best = &lanPeer{id: d.id, started: d.started}
	}
	for id, peer := range d.peers {
		if now.Sub(peer.seen) > lanPeerLifetime {
			delete(d.peers, id)
			continue
		}
		if best == nil || peer.started.Before(best.started) ||
			(peer.started.Equal(best.started) && peer.id < best.id) {
			copy := peer
			best = &copy
		}
	}
	if best == nil || best.id == d.id {
		return nil
	}
	return &lanTarget{address: best.address, port: best.port}
}

func (d *lanDiscovery) networkMode(now time.Time) string {
	if d.target(now) != nil {
		return "LAN"
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for id, peer := range d.peers {
		if now.Sub(peer.seen) > lanPeerLifetime {
			delete(d.peers, id)
			continue
		}
		return "LAN"
	}
	return "Solo"
}

func withLAN(next http.Handler, discovery *lanDiscovery) http.Handler {
	client := &http.Client{
		Transport: &http.Transport{Proxy: nil},
		Timeout:   1200 * time.Millisecond,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if discovery == nil {
			next.ServeHTTP(w, r)
			return
		}
		now := time.Now()
		w.Header().Set("X-Getij-Network", discovery.networkMode(now))
		if r.URL.Path != "/api/sea" || (r.Method != http.MethodGet && r.Method != http.MethodPost) {
			next.ServeHTTP(w, r)
			return
		}
		target := discovery.target(now)
		if target == nil {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method == http.MethodPost && !sameOrigin(r) {
			http.Error(w, "herkomst", http.StatusForbidden)
			return
		}
		upstreamURL := url.URL{
			Scheme:   "http",
			Host:     target.host(),
			Path:     r.URL.Path,
			RawQuery: r.URL.RawQuery,
		}
		upstream, err := http.NewRequestWithContext(r.Context(), r.Method, upstreamURL.String(), r.Body)
		if err != nil {
			http.Error(w, "LAN-opdracht maken", http.StatusBadGateway)
			return
		}
		upstream.Header = r.Header.Clone()
		upstream.Host = target.host()
		if r.Header.Get("Origin") != "" {
			upstream.Header.Set("Origin", "http://"+target.host())
		}
		removeHopHeaders(upstream.Header)

		response, err := client.Do(upstream)
		if err != nil {
			log.Printf("LAN-host %s niet bereikbaar: %v", target.host(), err)
			http.Error(w, "LAN-host niet bereikbaar", http.StatusBadGateway)
			return
		}
		defer response.Body.Close()
		copyHeaders(w.Header(), response.Header)
		w.Header().Set("X-Getij-Network", "LAN")
		w.WriteHeader(response.StatusCode)
		if _, err := io.Copy(w, response.Body); err != nil {
			log.Printf("LAN-antwoord van %s versturen: %v", target.host(), err)
		}
	})
}

func copyHeaders(destination, source http.Header) {
	for key, values := range source {
		if strings.EqualFold(key, "Connection") ||
			strings.EqualFold(key, "Keep-Alive") ||
			strings.EqualFold(key, "Proxy-Authenticate") ||
			strings.EqualFold(key, "Proxy-Authorization") ||
			strings.EqualFold(key, "TE") ||
			strings.EqualFold(key, "Trailer") ||
			strings.EqualFold(key, "Transfer-Encoding") ||
			strings.EqualFold(key, "Upgrade") {
			continue
		}
		for _, value := range values {
			destination.Add(key, value)
		}
	}
}

func removeHopHeaders(header http.Header) {
	for _, connectionHeader := range strings.Split(header.Get("Connection"), ",") {
		header.Del(strings.TrimSpace(connectionHeader))
	}
	for _, key := range []string{
		"Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization",
		"TE", "Trailer", "Transfer-Encoding", "Upgrade",
	} {
		header.Del(key)
	}
}
