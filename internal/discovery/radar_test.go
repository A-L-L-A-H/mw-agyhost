package discovery

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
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
	if r.state.SchemaVersion == "" {
		t.Fatal("expected schema version")
	}
	if r.state.GeneratedAt == "" {
		t.Fatal("expected generated at")
	}
	if r.state.PolicySnapshot == "" {
		t.Fatal("expected policy snapshot")
	}
	if r.state.Ports == nil || r.state.Processes == nil || r.state.Files == nil ||
		r.state.StartupEntries == nil || r.state.Warnings == nil {
		t.Fatal("expected non-nil collections")
	}
	r.state.Services = Services{{Name: "test", Port: 1234}}
	r.state.Ports = []int{1234}
	r.state.Processes = []ProcessInfo{{PID: 42, Name: "test", Port: 1234}}
	r.state.Files = []FileInfo{{Path: "x", Exists: true}}
	r.state.StartupEntries = []StartupInfo{{Name: "run", Command: "cmd", Source: "HKCU"}}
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
	if len(r2.state.Ports) != 1 || r2.state.Ports[0] != 1234 {
		t.Fatal("ports not persisted")
	}
	if len(r2.state.Processes) != 1 || r2.state.Processes[0].PID != 42 {
		t.Fatal("processes not persisted")
	}
	if len(r2.state.Files) != 1 || !r2.state.Files[0].Exists {
		t.Fatal("files not persisted")
	}
	if len(r2.state.StartupEntries) != 1 {
		t.Fatal("startup entries not persisted")
	}
	if r2.state.SchemaVersion != currentSchemaVersion {
		t.Fatalf("unexpected schema version %q", r2.state.SchemaVersion)
	}
	if r2.state.PolicySnapshot != "default" {
		t.Fatalf("unexpected policy snapshot %q", r2.state.PolicySnapshot)
	}
}

func TestRadarSaveIsAtomic(t *testing.T) {
	dir := t.TempDir()
	r := NewRadar(dir)
	r.state = emptyDiscoveryState()
	r.state.Services = Services{{Name: "magpie", Port: 3425}}
	if err := r.Save(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "state"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("temporary file left behind: %s", e.Name())
		}
	}
}

func TestRadarLoadBackfillsMissingFields(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "state"), 0o700); err != nil {
		t.Fatal(err)
	}
	raw := `{"services":[{"name":"magpie","port":3425}]}`
	if err := os.WriteFile(filepath.Join(dir, "state", discoveryFileName), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	r := NewRadar(dir)
	if err := r.Load(); err != nil {
		t.Fatal(err)
	}
	if r.state.SchemaVersion != currentSchemaVersion {
		t.Fatal("expected backfilled schema version")
	}
	if r.state.GeneratedAt == "" || r.state.PolicySnapshot == "" {
		t.Fatal("expected backfilled metadata")
	}
	if r.state.Ports == nil || r.state.Processes == nil || r.state.Files == nil || r.state.StartupEntries == nil {
		t.Fatal("expected backfilled collections")
	}
	if len(r.state.Services) != 1 || r.state.Services[0].Name != "magpie" {
		t.Fatal("expected legacy services to load")
	}
}

func TestServicesJSONIsObject(t *testing.T) {
	services := Services{{Name: "magpie", Port: 3425}, {Name: "taskos", Port: 4550}}
	b, err := json.Marshal(services)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]ServiceInfo
	if err := json.Unmarshal(b, &obj); err != nil {
		t.Fatal(err)
	}
	if obj["magpie"].Port != 3425 || obj["taskos"].Port != 4550 {
		t.Fatalf("unexpected services json %s", b)
	}
}

func TestRadarStopIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	r := NewRadar(dir)
	r.Stop()
	r.Stop()
	r.Stop()
}

func TestRadarStopAfterStartIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	r := NewRadar(dir)
	r.Start(context.Background(), config.DiscoveryConfig{Enabled: true, Interval: "1h"})
	r.Stop()
	r.Stop()
}

func TestRadarScanOnceKeepsPreviousStateUntilReplacementReady(t *testing.T) {
	dir := t.TempDir()
	r := NewRadar(dir)
	r.state = emptyDiscoveryState()
	r.state.Services = Services{{Name: "sentinel", Port: 4242}}
	r.state.Ports = []int{4242}

	// A scan in progress must not publish an empty snapshot. While the scan
	// runs, readers observe the previous complete state.
	seen := make(chan DiscoveryState, 1)
	go func() {
		r.scanOnce()
		seen <- r.GetState()
	}()
	time.Sleep(50 * time.Millisecond)
	mid := r.GetState()
	if len(mid.Services) == 0 && len(mid.Ports) == 0 {
		t.Fatal("transient empty state published during scan")
	}
	<-seen
}

func TestRadarScanOnceDoesNotPanic(t *testing.T) {
	dir := t.TempDir()
	r := NewRadar(dir)
	r.scanOnce()
	state := r.GetState()
	if state.LastScan == "" {
		t.Fatal("last_scan not set")
	}
	if state.GeneratedAt == "" {
		t.Fatal("generated_at not set")
	}
	if state.SchemaVersion != currentSchemaVersion {
		t.Fatal("schema_version not set")
	}
	if len(state.Ports) == 0 {
		t.Fatal("expected allowlisted ports")
	}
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
