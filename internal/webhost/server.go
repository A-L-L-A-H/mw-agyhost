package webhost

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/A-L-L-A-H/mw-agyhost/internal/approvals"
	"github.com/A-L-L-A-H/mw-agyhost/internal/chat"
	"github.com/A-L-L-A-H/mw-agyhost/internal/discovery"
	"github.com/A-L-L-A-H/mw-agyhost/internal/report"
	"github.com/A-L-L-A-H/mw-agyhost/internal/taskos"
)

type Server struct {
	addr       string
	token      string
	chat       *chat.Client
	radar      *discovery.Radar
	taskos     *taskos.Client
	approvals  *approvals.Manager
	dataDir    string
	killSwitch bool
	http       *http.Server
	ln         net.Listener
}

func New(chatClient *chat.Client, radar *discovery.Radar, taskosClient *taskos.Client, approvalMgr *approvals.Manager, dataDir string) *Server {
	if approvalMgr == nil {
		approvalMgr = approvals.NewManager()
	}
	return &Server{
		token:     fmt.Sprintf("%d", time.Now().UnixNano()),
		chat:      chatClient,
		radar:     radar,
		taskos:    taskosClient,
		approvals: approvalMgr,
		dataDir:   dataDir,
	}
}

func (s *Server) Start(ctx context.Context) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	s.ln = ln
	s.addr = "http://" + ln.Addr().String()
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleRoot)
	mux.HandleFunc("/chat", s.handlePage)
	mux.HandleFunc("/integrations", s.handlePage)
	mux.HandleFunc("/approvals", s.handlePage)
	mux.HandleFunc("/report", s.handlePage)
	mux.HandleFunc("/settings", s.handlePage)
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/discovery", s.handleDiscovery)
	mux.HandleFunc("/api/taskos", s.handleTaskOS)
	mux.HandleFunc("/api/chat", s.handleChat)
	mux.HandleFunc("/api/approvals", s.handleApprovals)
	mux.HandleFunc("/api/report", s.handleReport)
	mux.HandleFunc("/api/settings/kill-switch", s.handleKillSwitch)
	mux.HandleFunc("/.well-known/agy-capabilities", s.handleCapabilities)

	s.http = &http.Server{Handler: s.authMiddleware(mux), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		_ = s.http.Close()
	}()
	go func() { _ = s.http.Serve(ln) }()
	return nil
}

func (s *Server) Addr() string { return s.addr }

func (s *Server) Stop() error {
	if s.http != nil {
		return s.http.Close()
	}
	return nil
}

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if !strings.HasPrefix(host, "127.0.0.1:") && !strings.HasPrefix(host, "localhost:") {
			http.Error(w, "host not allowed", http.StatusForbidden)
			return
		}
		if r.URL.Path == "/" || r.URL.Path == "/chat" || r.URL.Path == "/integrations" || r.URL.Path == "/approvals" || r.URL.Path == "/report" || r.URL.Path == "/settings" {
			http.SetCookie(w, &http.Cookie{Name: "agy-host", Value: s.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		} else {
			c, err := r.Cookie("agy-host")
			if err != nil || c.Value != s.token {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(page("AGY Host", `<h1>AGY Host Assistant</h1><p>Local-first host companion.</p><p><a href="/chat">Chat</a> · <a href="/integrations">Integrations</a> · <a href="/approvals">Approvals</a> · <a href="/report">Report</a> · <a href="/settings">Settings</a></p>`)))
}

func (s *Server) handlePage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	switch r.URL.Path {
	case "/chat":
		_, _ = w.Write([]byte(page("Chat", `<h1>Chat</h1><div id="out"></div><input id="q" size="60"><button onclick="send()">Send</button><script>async function send(){const q=document.getElementById('q').value;const r=await fetch('/api/chat',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({message:q})});const t=await r.text();document.getElementById('out').innerText+=t+'\n';}</script>`)))
	case "/integrations":
		_, _ = w.Write([]byte(page("Integrations", `<h1>Integrations</h1><pre id="s"></pre><script>fetch('/api/discovery').then(r=>r.json()).then(d=>document.getElementById('s').textContent=JSON.stringify(d,null,2));fetch('/api/taskos').then(r=>r.json()).then(d=>document.getElementById('s').textContent+='\n'+JSON.stringify(d,null,2));</script>`)))
	case "/approvals":
		_, _ = w.Write([]byte(page("Approvals", `<h1>Approvals</h1><pre id="a"></pre><script>fetch('/api/approvals').then(r=>r.json()).then(d=>document.getElementById('a').textContent=JSON.stringify(d,null,2));</script>`)))
	case "/report":
		_, _ = w.Write([]byte(page("Report", `<h1>Daily Report</h1><pre id="r"></pre><script>fetch('/api/report').then(r=>r.text()).then(t=>document.getElementById('r').textContent=t);</script>`)))
	case "/settings":
		_, _ = w.Write([]byte(page("Settings", `<h1>Settings</h1><p>Kill Switch</p><button onclick="fetch('/api/settings/kill-switch',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({active:true})})">Enable</button><button onclick="fetch('/api/settings/kill-switch',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({active:false})})">Disable</button>`)))
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"ok": true, "address": s.addr, "posture": "local-first-read-only", "kill_switch": s.killSwitch})
}

func (s *Server) handleDiscovery(w http.ResponseWriter, r *http.Request) {
	if s.radar == nil {
		writeJSON(w, discovery.DiscoveryState{Services: []discovery.ServiceInfo{}})
		return
	}
	writeJSON(w, s.radar.GetState())
}

func (s *Server) handleTaskOS(w http.ResponseWriter, r *http.Request) {
	if s.taskos == nil {
		writeJSON(w, taskos.Status{Warnings: []string{"TaskOS client unavailable"}})
		return
	}
	writeJSON(w, s.taskos.Status(r.Context()))
}

type chatRequest struct {
	Message string `json:"message"`
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req chatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if req.Message == "" {
		http.Error(w, "empty message", http.StatusBadRequest)
		return
	}
	system := `You are AGY Host Assistant. Local-first, read-only by default. Never propose shell execution or destructive actions. If you need a tool, respond with JSON: {"capability":"host.status"} using only host.status, discovery.list, taskos.snapshot, report.latest, doctor.check.`
	messages := []chat.Message{
		{Role: "system", Content: system},
		{Role: "user", Content: req.Message},
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	var final strings.Builder
	for chunk := range s.chat.ChatStream(r.Context(), messages) {
		if chunk.Content != "" {
			_, _ = w.Write([]byte(chunk.Content))
			final.WriteString(chunk.Content)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
	}
	proposal, err := chat.ParseProposal(chat.WrapUntrusted(final.String()))
	if err == nil && chat.IsReadOnlyAllowed(proposal.Capability) && chat.RejectShellProposals(proposal) == nil {
		_, _ = w.Write([]byte("\n\n[read-only tool allowed: " + proposal.Capability + "]"))
	}
}

func (s *Server) handleApprovals(w http.ResponseWriter, r *http.Request) {
	if s.approvals == nil {
		writeJSON(w, []any{})
		return
	}
	writeJSON(w, s.approvals.List())
}

func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	if s.dataDir == "" {
		http.Error(w, "reporting unavailable", http.StatusServiceUnavailable)
		return
	}
	path, err := report.Latest(s.dataDir)
	if err != nil {
		http.Error(w, "no report yet", http.StatusNotFound)
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		http.Error(w, "read failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	_, _ = w.Write(b)
}

func (s *Server) handleKillSwitch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Active bool `json:"active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	s.killSwitch = req.Active
	if s.approvals != nil {
		s.approvals.KillSwitch(req.Active)
	}
	writeJSON(w, map[string]any{"kill_switch": s.killSwitch})
}

func (s *Server) handleCapabilities(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{
		"name":    "agy-host",
		"version": "0.1.0",
		"posture": "local-first-read-only",
		"capabilities": []map[string]string{
			{"name": "doctor", "tier": "0"},
			{"name": "discovery.list", "tier": "0"},
			{"name": "taskos.snapshot", "tier": "0"},
			{"name": "host.status", "tier": "0"},
			{"name": "kill-switch", "tier": "1"},
		},
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func page(title, body string) string {
	return `<!doctype html><html><head><meta charset="utf-8"><title>` + title + `</title><style>body{font:14px system-ui;background:#0b1020;color:#e8eefc;margin:2rem;max-width:900px}input,button{font:inherit;padding:.4rem}h1{color:#9ecbff}</style></head><body>` + body + `</body></html>`
}
