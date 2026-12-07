package main

import (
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
	for _, path := range []string{"/src/sea.mjs", "/src/sea-camera.mjs", "/src/sea-physics.mjs", "/src/sea-weather.mjs", "/src/coast.mjs", "/src/civilians.mjs", "/src/flight-safety.mjs"} {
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
