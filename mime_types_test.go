package main

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Modules moeten als JavaScript aankomen, ook op een Windows-laptop waar het register
// .mjs als text/plain kent. Anders laadt de browser geen enkele pagina.
func TestModulesKomenAanAlsJavaScript(t *testing.T) {
	r := &room{sea: newSea(time.Now()), state: newFlight(4), clients: make(map[chan []byte]bool)}
	h := r.handler()
	for _, path := range []string{"/src/sea.mjs", "/src/sea-camera.mjs", "/src/sea-physics.mjs", "/src/sea-weather.mjs", "/src/coast.mjs", "/src/civilians.mjs", "/src/flight-safety.mjs", "/vendor/babylon-8.0.0.js"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
			t.Fatalf("%s kwam aan als %q", path, ct)
		}
	}
}

func TestBabylonWordtLokaalEnGecomprimeerdGeleverd(t *testing.T) {
	r := &room{}
	handler := r.handler()
	for _, test := range []struct {
		accept string
		gzip   bool
	}{
		{"gzip, deflate, br", true},
		{"br, gzip;q=0.6", true},
		{"gzip;q=0, br", false},
		{"identity", false},
	} {
		request := httptest.NewRequest(http.MethodGet, "/"+babylonPath, nil)
		request.Header.Set("Accept-Encoding", test.accept)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK || (response.Header().Get("Content-Encoding") == "gzip") != test.gzip ||
			response.Header().Get("Vary") != "Accept-Encoding" || !strings.Contains(response.Header().Get("Cache-Control"), "immutable") {
			t.Fatalf("%q: status %d, headers %v", test.accept, response.Code, response.Header())
		}
		if test.gzip {
			reader, err := gzip.NewReader(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := io.ReadAll(reader)
			reader.Close()
			normal, fileErr := assets.ReadFile(babylonPath)
			if err != nil || fileErr != nil || string(decoded) != string(normal) {
				t.Fatal("gecomprimeerde Babylon-bundel wijkt af van het lokale bestand")
			}
		}
	}
}
