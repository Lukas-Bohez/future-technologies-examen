package main

import (
	"sync"

	"boswacht/internal/telemetry"
	"boswacht/internal/tello"
)

// startBenchMock gebruikt een lokale nep-Tello zonder opstijgrechten.
func startBenchMock() (*hardwarePilot, func(), error) {
	mock, err := tello.NewMock()
	if err != nil {
		return nil, nil, err
	}
	link, err := tello.Dial("", mock.Addr())
	if err != nil {
		mock.Close()
		return nil, nil, err
	}
	read := func() telemetry.Measurement {
		height, _ := mock.State()
		battery := 74
		return telemetry.Measurement{Status: "ontvangen", Height: &height, Battery: &battery}
	}
	done := make(chan struct{})
	h := runHardwarePilot(link, "nep-Tello op loopback", false, read, done)
	h.mock = true
	var once sync.Once
	return h, func() {
		once.Do(func() {
			close(done)
			link.Close()
			mock.Close()
		})
	}, nil
}
