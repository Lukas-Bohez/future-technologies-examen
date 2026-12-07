package main

import (
	"reflect"
	"testing"
)

func TestBrugPraatAltijdLokaalMetDezeServer(t *testing.T) {
	for addr, want := range map[string]string{
		"0.0.0.0:4175":   "http://127.0.0.1:4175",
		"127.0.0.1:4192": "http://127.0.0.1:4192",
		"[::]:5000":      "http://127.0.0.1:5000",
		"onzin":          "http://127.0.0.1:4175",
	} {
		if got := brugServer(addr); got != want {
			t.Errorf("brugServer(%q) = %q, wil %q", addr, got, want)
		}
	}
	if got := brugArgs("0.0.0.0:4175", "usb"); !reflect.DeepEqual(got, []string{"-server", "http://127.0.0.1:4175"}) {
		t.Errorf("usb: %v", got)
	}
	if got := brugArgs("0.0.0.0:4175", "wifi"); !reflect.DeepEqual(got, []string{"-server", "http://127.0.0.1:4175", "-wifi", ":4210"}) {
		t.Errorf("wifi: %v", got)
	}
}

func TestZonderBrugStartGetijGewoon(t *testing.T) {
	ingebouwdeBrug = nil
	if pad, err := vindBrug(); err != nil || pad != "" {
		t.Fatalf("een gewone build zonder brug vond %q (%v)", pad, err)
	}
	startGolfwacht("127.0.0.1:4175", "usb") // mag niets doen en niet vastlopen
	startGolfwacht("127.0.0.1:4175", "uit")
}
