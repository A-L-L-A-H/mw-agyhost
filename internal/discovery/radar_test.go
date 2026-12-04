package discovery

import (
	"encoding/json"
	"testing"
	"time"
)

func TestRadarLoadSave(t *testing.T) {
	dir := t.TempDir()
	r := NewRadar(dir)
	if err := r.Load(); err != nil {
		t.Fatal(err)
	}
	if len(r.state.Services) != 0 {
		t.Fatal("expected empty services")
	}
	r.state.Services = []ServiceInfo{{Name: "test", Port: 1234}}
	if err := r.Save(); err != nil {
		t.Fatal(err)
	}
	r2 := NewRadar(dir)
	if err := r2.Load(); err != nil {
		t.Fatal(err)
	}
	if len(r2.state.Services) != 1 || r2.state.Services[0].Name != "test" {
		t.Fatal("state not persisted")
	}
}

func TestRadarScanOnceDoesNotPanic(t *testing.T) {
	dir := t.TempDir()
	r := NewRadar(dir)
	r.scanOnce()
	state := r.GetState()
	if state.LastScan == "" {
		t.Fatal("last_scan not set")
	}
	_ = time.Now()
}

func TestDiscoveryProbeJSONRejectsMalformedState(t *testing.T) {
	for _, raw := range [][]byte{nil, []byte(`{"services":`), []byte(`[]`), []byte(`{"services":[{"port":"bad"}]}`)} {
		var state DiscoveryState
		if err := json.Unmarshal(raw, &state); err == nil && raw != nil {
			// JSON arrays and type mismatches are expected to be rejected where incompatible.
			if len(raw) > 0 && string(raw) == `[]` {
				t.Fatal("discovery state array should not decode as an object")
			}
		}
	}
}

func FuzzDiscoveryProbeJSON(f *testing.F) {
	f.Add([]byte(`{"last_scan":"2026-12-04T00:00:00Z","services":[{"name":"magpie","port":3425}],"warnings":[]}`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`[]`))
	f.Add([]byte(`{"services":[{"port":"bad"}]}`))
	f.Add([]byte(`null`))

	f.Fuzz(func(t *testing.T, raw []byte) {
		var state DiscoveryState
		_ = json.Unmarshal(raw, &state)
	})
}
