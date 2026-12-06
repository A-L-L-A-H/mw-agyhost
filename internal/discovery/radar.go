package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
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
	Models       []string `json:"models,omitempty"`
	APIs         []string `json:"apis,omitempty"`
	MCPHub       string   `json:"mcp_hub,omitempty"`
	Version      string   `json:"version,omitempty"`
}

// Services is the detected-service list. It marshals to the Phase 1
// services object ({"magpie":{...},"taskos":{...},...}) while still decoding
// the legacy array form so older discovery.json files keep loading.
type Services []ServiceInfo

func (s Services) MarshalJSON() ([]byte, error) {
	obj := map[string]ServiceInfo{}
	for _, svc := range s {
		obj[svc.Name] = svc
	}
	return json.Marshal(obj)
}

func (s *Services) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "null" {
		*s = Services{}
		return nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var list []ServiceInfo
		if err := json.Unmarshal(data, &list); err != nil {
			return err
		}
		*s = Services(list)
		return nil
	}
	if strings.HasPrefix(trimmed, "{") {
		var obj map[string]ServiceInfo
		if err := json.Unmarshal(data, &obj); err != nil {
			return err
		}
		list := make(Services, 0, len(obj))
		for name, svc := range obj {
			if svc.Name == "" {
				svc.Name = name
			}
			list = append(list, svc)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
		*s = list
		return nil
	}
	return fmt.Errorf("services must be an object or array")
}

type ProcessInfo struct {
	PID     int    `json:"pid"`
	Name    string `json:"name"`
	ExePath string `json:"exe_path"`
	Owner   string `json:"owner"`
	Port    int    `json:"port"`
}

type FileInfo struct {
	Path    string `json:"path"`
	Exists  bool   `json:"exists"`
	ModTime string `json:"mod_time,omitempty"`
}

type StartupInfo struct {
	Name    string `json:"name"`
	Command string `json:"command"`
	Source  string `json:"source"`
}

type DiscoveryState struct {
	SchemaVersion  string        `json:"schema_version"`
	GeneratedAt    string        `json:"generated_at"`
	PolicySnapshot string        `json:"policy_snapshot"`
	Ports          []int         `json:"ports"`
	Processes      []ProcessInfo `json:"processes"`
	Files          []FileInfo    `json:"files"`
	StartupEntries []StartupInfo `json:"startup_entries"`
	Services       Services      `json:"services"`
	Warnings       []string      `json:"warnings"`

	// LastScan is retained for backward compatibility with existing consumers.
	LastScan string `json:"last_scan,omitempty"`
}

const (
	discoveryFileName    = "discovery.json"
	allowLoopbackOnly    = true
	currentSchemaVersion = "1"

	magpiePort   = 3425
	taskosPort   = 4550
	ollamaPort   = 11434
	lmstudioPort = 1234

	taskosHKCURunValue = "MoonWitnessPlanTaskOS"
)

// taskosReadOnlyEndpoints is the allowlist of TaskOS endpoints the radar may
// probe. Nothing outside this list is called.
var taskosReadOnlyEndpoints = []string{
	"/healthz",
	"/.well-known/mw-capabilities",
	"/api/snapshot",
	"/api/policy",
	"/api/automation/status",
	"/api/scheduler/status",
	"/api/registry",
	"/api/proofs",
	"/api/graph",
	"/api/impact",
	"/api/reconciliation",
	"/api/swarm",
	"/api/mesh",
}

var allowList = map[int]string{
	magpiePort:   "magpie",
	taskosPort:   "taskos",
	ollamaPort:   "ollama",
	lmstudioPort: "lmstudio",
}

type Radar struct {
	dataDir string
	mu      sync.RWMutex
	state   DiscoveryState
	ticker  *time.Ticker
	stopCh  chan struct{}
	stopOne sync.Once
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
			r.state = emptyDiscoveryState()
			return nil
		}
		return err
	}
	var state DiscoveryState
	if err := json.Unmarshal(b, &state); err != nil {
		return err
	}
	normalizeState(&state)
	r.state = state
	return nil
}

func emptyDiscoveryState() DiscoveryState {
	return DiscoveryState{
		SchemaVersion:  currentSchemaVersion,
		GeneratedAt:    time.Now().UTC().Format(time.RFC3339Nano),
		PolicySnapshot: "default",
		Ports:          []int{},
		Processes:      []ProcessInfo{},
		Files:          []FileInfo{},
		StartupEntries: []StartupInfo{},
		Services:       Services{},
		Warnings:       []string{},
	}
}

func normalizeState(s *DiscoveryState) {
	if s.SchemaVersion == "" {
		s.SchemaVersion = currentSchemaVersion
	}
	if s.GeneratedAt == "" {
		s.GeneratedAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if s.PolicySnapshot == "" {
		s.PolicySnapshot = "default"
	}
	if s.Ports == nil {
		s.Ports = []int{}
	}
	if s.Processes == nil {
		s.Processes = []ProcessInfo{}
	}
	if s.Files == nil {
		s.Files = []FileInfo{}
	}
	if s.StartupEntries == nil {
		s.StartupEntries = []StartupInfo{}
	}
	if s.Services == nil {
		s.Services = Services{}
	}
	if s.Warnings == nil {
		s.Warnings = []string{}
	}
}

// Save writes discovery.json atomically: content goes to a temporary file in
// the same directory and is then renamed over the destination.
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
	tempFile, err := os.CreateTemp(filepath.Dir(path), discoveryFileName+".*.tmp")
	if err != nil {
		return err
	}
	tempPath := tempFile.Name()
	defer func() {
		_ = os.Remove(tempPath)
	}()
	if err := tempFile.Chmod(0o600); err != nil && runtime.GOOS != "windows" {
		_ = tempFile.Close()
		return err
	}
	if _, err := tempFile.Write(b); err != nil {
		_ = tempFile.Close()
		return err
	}
	if err := tempFile.Sync(); err != nil {
		_ = tempFile.Close()
		return err
	}
	if err := tempFile.Close(); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}

func (r *Radar) Start(ctx context.Context, cfg config.DiscoveryConfig) {
	if !cfg.Enabled {
		return
	}
	select {
	case <-r.stopCh:
		// Already stopped; do not start a goroutine that can never be stopped.
		return
	default:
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

// Stop halts the scan loop. It is idempotent: calling it more than once is
// safe and never panics on a double channel close.
func (r *Radar) Stop() {
	r.stopOne.Do(func() {
		if r.ticker != nil {
			r.ticker.Stop()
		}
		close(r.stopCh)
	})
	r.wg.Wait()
}

func (r *Radar) ScanOnce() { r.scanOnce() }

func (r *Radar) scanOnce() {
	// The previous state stays published until a complete replacement has been
	// gathered, so concurrent readers never observe a transient empty snapshot.
	now := time.Now().UTC().Format(time.RFC3339Nano)
	next := DiscoveryState{
		SchemaVersion:  currentSchemaVersion,
		GeneratedAt:    now,
		PolicySnapshot: "default",
		LastScan:       now,
		Ports:          []int{},
		Processes:      []ProcessInfo{},
		Files:          []FileInfo{},
		StartupEntries: []StartupInfo{},
		Services:       Services{},
		Warnings:       []string{},
	}

	var services Services
	ports := make([]int, 0, len(allowList))
	processes := []ProcessInfo{}
	files := []FileInfo{}
	startup := []StartupInfo{}
	warnings := []string{}

	for port, name := range allowList {
		if allowLoopbackOnly && !isLoopbackPort(port) {
			continue
		}
		ports = append(ports, port)
		info, ok := probePort(port, name)
		if !ok {
			continue
		}
		services = append(services, info)
		processes = append(processes, ProcessInfo{
			PID: info.PID, Name: info.Name, ExePath: info.ExePath, Owner: info.Owner, Port: info.Port,
		})
	}

	sort.Slice(ports, func(i, j int) bool { return ports[i] < ports[j] })
	sort.Slice(services, func(i, j int) bool {
		if services[i].Port != services[j].Port {
			return services[i].Port < services[j].Port
		}
		return services[i].Name < services[j].Name
	})
	sort.Slice(processes, func(i, j int) bool { return processes[i].Port < processes[j].Port })

	// Read-only file signals for the TaskOS runtime.
	taskosHome, err := os.UserHomeDir()
	if err == nil {
		taskosRoot := filepath.Join(taskosHome, ".plan-taskos")
		for _, name := range []string{"config.json", "mcp.json", "registry.json", "observatory.pid"} {
			p := filepath.Join(taskosRoot, name)
			fi := FileInfo{Path: p}
			if stat, err := os.Stat(p); err == nil {
				fi.Exists = true
				fi.ModTime = stat.ModTime().UTC().Format(time.RFC3339Nano)
			}
			files = append(files, fi)
		}
	}

	// Startup entries and warnings are Windows-only signals.
	if runtime.GOOS == "windows" {
		startup = detectStartupEntries()
		warnings = append(warnings, detectWarnings()...)
	}

	next.Ports = ports
	next.Processes = processes
	next.Files = files
	next.StartupEntries = startup
	next.Services = services
	next.Warnings = warnings
	r.mu.Lock()
	r.state = next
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

	switch name {
	case "magpie":
		info.Capabilities = []string{"chat", "models", "mcp"}
		info.Endpoints = []string{"GET /", "GET /v1/models", "GET /v1/magpie/mcp", "POST /v1/chat/completions"}
		handshakeMagpie(&info)
	case "taskos":
		info.Capabilities = []string{"read-only", "registry", "snapshot", "policy", "proofs", "graph", "impact", "swarm", "mesh"}
		info.Endpoints = []string{"GET /healthz", "GET /.well-known/mw-capabilities", "GET /api/snapshot", "GET /api/registry", "GET /api/proofs", "GET /api/graph", "GET /api/impact", "GET /api/swarm", "GET /api/mesh"}
		handshakeTaskOS(&info)
	case "ollama":
		info.Capabilities = []string{"chat", "embeddings", "models"}
		info.Endpoints = []string{"GET /api/tags", "POST /api/chat", "POST /api/embeddings"}
	case "lmstudio":
		info.Capabilities = []string{"chat", "models"}
		info.Endpoints = []string{"GET /v1/models", "POST /v1/chat/completions"}
	}

	return info, true
}

// httpGetJSON performs a strict loopback-only GET and decodes JSON into dst.
func httpGetJSON(port int, path string, dst any) error {
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	client := &http.Client{Timeout: 400 * time.Millisecond}
	url := fmt.Sprintf("http://%s%s", addr, path)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s returned %d", path, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(dst)
}

func handshakeMagpie(info *ServiceInfo) {
	// GET / -> name, version, pid, models, apis, mcp_hub
	var root struct {
		Name    string   `json:"name"`
		Version string   `json:"version"`
		PID     int      `json:"pid"`
		Models  []string `json:"models"`
		APIs    []string `json:"apis"`
		MCPHub  string   `json:"mcp_hub"`
	}
	if err := httpGetJSON(info.Port, "/", &root); err == nil {
		if root.Name != "" {
			info.Name = root.Name
		}
		if root.Version != "" {
			info.Version = root.Version
		}
		if root.PID != 0 {
			info.PID = root.PID
		}
		if len(root.Models) > 0 {
			info.Models = root.Models
		}
		if len(root.APIs) > 0 {
			info.APIs = root.APIs
		}
		if root.MCPHub != "" {
			info.MCPHub = root.MCPHub
		}
	}

	// GET /v1/models
	var modelsResp struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := httpGetJSON(info.Port, "/v1/models", &modelsResp); err == nil {
		ids := make([]string, 0, len(modelsResp.Data))
		for _, m := range modelsResp.Data {
			if m.ID != "" {
				ids = append(ids, m.ID)
			}
		}
		if len(ids) > 0 {
			info.Models = ids
		}
	}

	// GET /v1/magpie/mcp
	var mcpResp struct {
		Hub   string `json:"hub"`
		URL   string `json:"url"`
		Tools []any  `json:"tools"`
	}
	if err := httpGetJSON(info.Port, "/v1/magpie/mcp", &mcpResp); err == nil {
		if mcpResp.Hub != "" {
			info.MCPHub = mcpResp.Hub
		} else if mcpResp.URL != "" {
			info.MCPHub = mcpResp.URL
		}
	}
}

func handshakeTaskOS(info *ServiceInfo) {
	// GET /healthz then /.well-known/mw-capabilities
	var health struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	if err := httpGetJSON(info.Port, "/healthz", &health); err == nil {
		if health.Version != "" {
			info.Version = health.Version
		}
	}
	var caps struct {
		Capabilities []string `json:"capabilities"`
		Endpoints    []string `json:"endpoints"`
	}
	if err := httpGetJSON(info.Port, "/.well-known/mw-capabilities", &caps); err == nil {
		if len(caps.Capabilities) > 0 {
			info.Capabilities = caps.Capabilities
		}
		for _, ep := range caps.Endpoints {
			normalized := strings.TrimPrefix(strings.TrimSpace(ep), "GET ")
			if taskosReadOnlyEndpoint(normalized) {
				found := false
				for _, existing := range info.Endpoints {
					if existing == normalized || existing == "GET "+normalized {
						found = true
						break
					}
				}
				if !found {
					info.Endpoints = append(info.Endpoints, "GET "+normalized)
				}
			}
		}
	}
}

// taskosReadOnlyEndpoint filters the advertised TaskOS capability list down to
// the read-only endpoints. Mutation endpoints are never advertised by the
// radar and are never called.
func taskosReadOnlyEndpoint(endpoint string) bool {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return false
	}
	for _, allowed := range taskosReadOnlyEndpoints {
		if endpoint == allowed {
			return true
		}
		if strings.EqualFold(endpoint, "GET "+allowed) {
			return true
		}
	}
	return false
}

// detectStartupEntries reads HKCU Run entries without mutating anything.
func detectStartupEntries() []StartupInfo {
	entries := []StartupInfo{}
	if runtime.GOOS != "windows" {
		return entries
	}
	out, err := exec.Command("reg", "query", `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`).Output()
	if err != nil {
		return entries
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "HKEY_") {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 3 {
			continue
		}
		if !strings.HasPrefix(strings.ToUpper(parts[1]), "REG_") {
			continue
		}
		name := parts[0]
		command := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), name))
		command = strings.TrimSpace(strings.TrimPrefix(command, parts[1]))
		if name == "" || command == "" {
			continue
		}
		entries = append(entries, StartupInfo{Name: name, Command: command, Source: "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Run"})
	}
	return entries
}

// detectWarnings reports known host signals. It never dials or mutates.
func detectWarnings() []string {
	warnings := []string{}
	if bind := detectNonLoopbackBinding(magpiePort); bind != "" {
		warnings = append(warnings, fmt.Sprintf("Magpie non-loopback binding detected at %s; only 127.0.0.1 is probed and non-loopback access is refused", bind))
	}
	if hasHKCURun(taskosHKCURunValue) && !hasScheduledTask(taskosHKCURunValue) {
		warnings = append(warnings, fmt.Sprintf("TaskOS HKCU Run entry %q exists without a matching scheduled task", taskosHKCURunValue))
	}
	return warnings
}

// detectNonLoopbackBinding inspects the local TCP listener table and returns
// the first non-loopback local address bound to port, if any.
func detectNonLoopbackBinding(port int) string {
	if runtime.GOOS != "windows" {
		return ""
	}
	out, err := exec.Command("netstat", "-ano", "-p", "tcp").Output()
	if err != nil {
		return ""
	}
	needle := fmt.Sprintf(":%d", port)
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		if !strings.HasPrefix(strings.ToUpper(fields[0]), "TCP") {
			continue
		}
		if len(fields) < 4 || !strings.EqualFold(fields[3], "LISTENING") {
			continue
		}
		local := fields[1]
		if !strings.HasSuffix(local, needle) {
			continue
		}
		host := strings.TrimSuffix(local, needle)
		ip := net.ParseIP(host)
		if ip == nil {
			continue
		}
		if !ip.IsLoopback() {
			return local
		}
	}
	return ""
}

func hasHKCURun(valueName string) bool {
	if runtime.GOOS != "windows" {
		return false
	}
	out, err := exec.Command("reg", "query", `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, "/v", valueName).Output()
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(string(out)), strings.ToLower(valueName))
}

func hasScheduledTask(name string) bool {
	if runtime.GOOS != "windows" {
		return false
	}
	out, err := exec.Command("schtasks", "/Query", "/FO", "CSV").Output()
	if err != nil {
		return false
	}
	lower := strings.ToLower(string(out))
	return strings.Contains(lower, strings.ToLower(name))
}

func (r *Radar) GetState() DiscoveryState {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.state
}
