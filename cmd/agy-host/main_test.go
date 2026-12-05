package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
	"github.com/A-L-L-A-H/mw-agyhost/internal/daemon"
)

func TestNewProductionHostRequiresPersistedDaemonState(t *testing.T) {
	tmpDir := t.TempDir()
	if _, err := newProductionHost(config.Default(), tmpDir); err == nil {
		t.Fatal("newProductionHost must fail closed when daemon state is missing")
	}
}

func TestNewProductionHostInjectsDaemonAndApprovals(t *testing.T) {
	tmpDir := t.TempDir()
	stateDir := filepath.Join(tmpDir, "state")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	state := map[string]bool{"active": false}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(stateDir, "kill-switch.json")
	if err := os.WriteFile(statePath, data, 0o600); err != nil {
		t.Fatal(err)
	}

	host, err := newProductionHost(config.Default(), tmpDir)
	if err != nil {
		t.Fatalf("newProductionHost failed: %v", err)
	}
	if host.daemon == nil {
		t.Fatal("production host must retain daemon")
	}
	if host.web == nil {
		t.Fatal("production host must retain webhost")
	}
	if host.radar == nil || host.daemon.Radar() != host.radar {
		t.Fatal("production host radar must be daemon radar")
	}
	if host.daemon.Approvals() == nil {
		t.Fatal("production host must use daemon approvals")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := host.daemon.Start(ctx); err != nil {
		t.Fatalf("daemon Start failed: %v", err)
	}
	t.Cleanup(func() { _ = host.daemon.Stop() })
	if err := host.web.Start(ctx); err != nil {
		t.Fatalf("webhost Start failed: %v", err)
	}
	t.Cleanup(func() { _ = host.web.Stop() })

	if err := host.daemon.SetKillSwitch(true); err != nil {
		t.Fatalf("SetKillSwitch failed: %v", err)
	}
	if !host.daemon.KillSwitch() {
		t.Fatal("kill switch must be active after mutation")
	}

	raw, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	var persisted struct {
		Active bool `json:"active"`
	}
	if err := json.Unmarshal(raw, &persisted); err != nil {
		t.Fatal(err)
	}
	if !persisted.Active {
		t.Fatal("kill switch mutation must persist to disk")
	}

	reloaded := newDaemonForTest(config.Default(), tmpDir)
	if !reloaded.KillSwitch() {
		t.Fatal("reloaded daemon must observe persisted kill switch")
	}
}

func newDaemonForTest(cfg config.Config, dataDir string) *daemon.Server {
	return daemon.NewServer(cfg, dataDir)
}
