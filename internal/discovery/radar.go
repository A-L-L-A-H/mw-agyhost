package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
)

type ServiceInfo struct {
	Name         string   `json:"name"`
	Port         int      `json:"port"`
	Protocol     string   `json:"protocol"`
	PID          int      `json:"pid"`
	ExePath      string   `json:"exe_path"`
	Owner        string   `json:"owner"`
	Signed       bool     `json:"signed"`
	VerifiedAt   string   `json:"verified_at"`
	Capabilities []string `json:"capabilities,omitempty"`
	Endpoints    []string `json:"endpoints,omitempty"`
}

type DiscoveryState struct {
	LastScan string        `json:"last_scan"`
	Services []ServiceInfo `json:"services"`
	Warnings []string      `json:"warnings"`
}

const (
	discoveryFileName = "discovery.json"
	allowLoopbackOnly = true
)

var allowList = map[int]string{
	3425:  "magpie",
	4550:  "taskos",
	11434: "ollama",
	1234:  "lmstudio",
}

type Radar struct {
	dataDir string
	mu      sync.RWMutex
	state   DiscoveryState
	ticker  *time.Ticker
	stopCh  chan struct{}
	wg      sync.WaitGroup
}

func NewRadar(dataDir string) *Radar {
	return &Radar{
		dataDir: dataDir,
		stopCh:  make(chan struct{}),
	}
}

func (r *Radar) Load() error {
	path := filepath.Join(r.dataDir, "state", discoveryFileName)
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			r.state = DiscoveryState{Services: []ServiceInfo{}, Warnings: []string{}}
			return nil
		}
		return err
	}
	return json.Unmarshal(b, &r.state)
}

func (r *Radar) Save() error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	path := filepath.Join(r.dataDir, "state", discoveryFileName)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r.state, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

func (r *Radar) Start(ctx context.Context, cfg config.DiscoveryConfig) {
	if !cfg.Enabled {
		return
	}
	interval, err := time.ParseDuration(cfg.Interval)
	if err != nil {
		interval = 5 * time.Minute
	}
	r.ticker = time.NewTicker(interval)
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		r.scanOnce()
		for {
			select {
			case <-r.ticker.C:
				r.scanOnce()
			case <-r.stopCh:
				return
			case <-ctx.Done():
				return
			}
		}
	}()
}

func (r *Radar) Stop() {
	if r.ticker != nil {
		r.ticker.Stop()
	}
	close(r.stopCh)
	r.wg.Wait()
}

func (r *Radar) ScanOnce() { r.scanOnce() }

func (r *Radar) scanOnce() {
	r.mu.Lock()
	r.state.LastScan = time.Now().UTC().Format(time.RFC3339Nano)
	r.state.Warnings = nil
	var services []ServiceInfo

	for port, name := range allowList {
		if allowLoopbackOnly && !isLoopbackPort(port) {
			continue
		}
		info, ok := probePort(port, name)
		if ok {
			services = append(services, info)
		}
	}

	r.state.Services = services
	r.mu.Unlock()
	_ = r.Save()
}

func isLoopbackPort(port int) bool { return true }

func probePort(port int, name string) (ServiceInfo, bool) {
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	d := net.Dialer{Timeout: 200 * time.Millisecond}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return ServiceInfo{}, false
	}
	_ = conn.Close()

	pid, exePath, owner := getProcessInfo(port)
	signed := verifyAuthenticode(exePath)

	info := ServiceInfo{
		Name:       name,
		Port:       port,
		Protocol:   "tcp",
		PID:        pid,
		ExePath:    exePath,
		Owner:      owner,
		Signed:     signed,
		VerifiedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}

	if name == "magpie" {
		info.Capabilities = []string{"chat", "models", "mcp"}
		info.Endpoints = []string{"GET /", "GET /v1/models", "GET /v1/magpie/mcp", "POST /v1/chat/completions"}
	}
	if name == "taskos" {
		info.Capabilities = []string{"read-only", "registry", "snapshot", "policy", "proofs", "graph", "impact", "swarm", "mesh"}
		info.Endpoints = []string{"GET /healthz", "GET /.well-known/mw-capabilities", "GET /api/snapshot", "GET /api/registry", "GET /api/proofs", "GET /api/graph", "GET /api/impact", "GET /api/swarm", "GET /api/mesh"}
	}
	if name == "ollama" {
		info.Capabilities = []string{"chat", "embeddings", "models"}
		info.Endpoints = []string{"GET /api/tags", "POST /api/chat", "POST /api/embeddings"}
	}
	if name == "lmstudio" {
		info.Capabilities = []string{"chat", "models"}
		info.Endpoints = []string{"GET /v1/models", "POST /v1/chat/completions"}
	}

	return info, true
}

func getProcessInfo(port int) (int, string, string) {
	if runtime.GOOS == "windows" {
		return getProcessInfoWindows(port)
	}
	return 0, "", ""
}

func verifyAuthenticode(path string) bool {
	if runtime.GOOS == "windows" {
		return verifyAuthenticodeWindows(path)
	}
	return false
}

func (r *Radar) GetState() DiscoveryState {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.state
}
