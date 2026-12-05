package webhost

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/A-L-L-A-H/mw-agyhost/internal/approvals"
	"github.com/A-L-L-A-H/mw-agyhost/internal/chat"
	"github.com/A-L-L-A-H/mw-agyhost/internal/discovery"
	"github.com/A-L-L-A-H/mw-agyhost/internal/integrations"
	"github.com/A-L-L-A-H/mw-agyhost/internal/policy"
	"github.com/A-L-L-A-H/mw-agyhost/internal/report"
	"github.com/A-L-L-A-H/mw-agyhost/internal/security"
	"github.com/A-L-L-A-H/mw-agyhost/internal/taskos"
)

//go:embed pages/*.html assets/*
var webAssets embed.FS

// pageTemplates maps a route path to its embedded HTML template.
var pageTemplates = map[string]string{
	"/":             "pages/index.html",
	"/chat":         "pages/chat.html",
	"/integrations": "pages/integrations.html",
	"/approvals":    "pages/approvals.html",
	"/report":       "pages/report.html",
	"/settings":     "pages/settings.html",
	"/mesh":         "pages/mesh.html",
}

// publicPages is the set of routes that receive the session cookie instead of
// requiring one. Every other route needs the exact agy-host cookie.
// Static assets are public for the same reason the pages are: they carry no
// host data and are needed to render the pages themselves.
var publicPages = map[string]bool{
	"/":             true,
	"/chat":         true,
	"/integrations": true,
	"/approvals":    true,
	"/report":       true,
	"/settings":     true,
	"/mesh":         true,
}

// publicAssetPrefix marks the embedded static asset tree as publicly
// readable. Only paths under this prefix bypass the cookie requirement.
const publicAssetPrefix = "/assets/"

// KillSwitchDaemon is the daemon-owned kill-switch mutation path. WebHost must
// not persist kill-switch state itself; the injected daemon owns persistence.
type KillSwitchDaemon interface {
	SetKillSwitch(bool) error
	KillSwitch() bool
}

type Server struct {
	addr           string
	token          string
	chat           *chat.Client
	radar          *discovery.Radar
	taskos         *taskos.Client
	approvals      *approvals.Manager
	dataDir        string
	approvalMu     sync.Mutex
	daemon         KillSwitchDaemon
	approvalReplay *security.ReplayStore
	http           *http.Server
	ln             net.Listener
	integrations   *integrations.MCPHub
}

// New keeps the original five-argument constructor. The optional sixth
// argument injects the daemon-owned persistence path.
func New(chatClient *chat.Client, radar *discovery.Radar, taskosClient *taskos.Client, approvalMgr *approvals.Manager, dataDir string, daemon ...KillSwitchDaemon) *Server {
	if approvalMgr == nil {
		approvalMgr = approvals.NewManager()
	}
	var daemonMutator KillSwitchDaemon
	if len(daemon) > 0 && daemon[0] != nil {
		daemonMutator = daemon[0]
	}
	return &Server{
		token:          fmt.Sprintf("%d", time.Now().UnixNano()),
		chat:           chatClient,
		radar:          radar,
		taskos:         taskosClient,
		approvals:      approvalMgr,
		dataDir:        dataDir,
		daemon:         daemonMutator,
		approvalReplay: security.NewReplayStore(security.MaxTokenLifetime),
		integrations:   integrations.NewMCPHub(integrations.NewAdapterRegistry()),
	}
}

// ServeHTTP implements http.Handler so tests (and callers) can drive the
// server through httptest.NewRecorder without needing the unexported handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.http.Handler.ServeHTTP(w, r)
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
	mux.HandleFunc("/mesh", s.handlePage)
	mux.HandleFunc("/assets/", s.handleAsset)
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/discovery", s.handleDiscovery)
	mux.HandleFunc("/api/taskos", s.handleTaskOS)
	mux.HandleFunc("/api/chat", s.handleChat)
	mux.HandleFunc("/api/approvals", s.handleApprovals)
	mux.HandleFunc("/api/report", s.handleReport)
	mux.HandleFunc("/api/settings/kill-switch", s.handleKillSwitch)
	mux.HandleFunc("/api/integrations", s.handleIntegrations)
	mux.HandleFunc("/api/integrations/capabilities", s.handleIntegrationCapabilities)
	mux.HandleFunc("/api/integrations/refresh", s.handleIntegrationRefresh)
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
		if !s.allowedHost(r.Host) {
			http.Error(w, "host not allowed", http.StatusForbidden)
			return
		}
		if publicPages[r.URL.Path] || strings.HasPrefix(r.URL.Path, publicAssetPrefix) {
			http.SetCookie(w, &http.Cookie{
				Name: "agy-host", Value: s.token, Path: "/", HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
			})
		} else if !s.hasExactCookie(r) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// allowedHost requires the exact loopback Host and exact listener port of
// this Server. Loopback aliases (127.0.0.1 and localhost) are accepted only when
// paired with the active listener port.
func (s *Server) allowedHost(hostport string) bool {
	if s == nil {
		return false
	}
	hostport = strings.TrimSpace(hostport)
	if hostport == "" {
		return false
	}

	listenerAddress := ""
	if s.ln != nil {
		listenerAddress = s.ln.Addr().String()
	} else if s.addr != "" {
		listenerURL, err := url.Parse(s.addr)
		if err == nil {
			listenerAddress = listenerURL.Host
		}
	}
	if listenerAddress == "" {
		return false
	}

	listenerHost, listenerPort, err := net.SplitHostPort(listenerAddress)
	if err != nil {
		return false
	}
	requestHost, requestPort, err := net.SplitHostPort(hostport)
	if err != nil {
		return false
	}
	if requestPort != listenerPort {
		return false
	}
	if !exactLoopbackName(requestHost) {
		return false
	}
	if listenerHost == "" || !exactLoopbackName(listenerHost) {
		return false
	}
	return true
}

func exactLoopbackName(host string) bool {
	host = strings.TrimSpace(host)
	return host == "127.0.0.1" || strings.EqualFold(host, "localhost")
}

func (s *Server) hasExactCookie(r *http.Request) bool {
	matches := 0
	for _, c := range r.Cookies() {
		if c.Name != "agy-host" {
			continue
		}
		matches++
		if c.Value != s.token {
			return false
		}
	}
	return matches == 1
}

func (s *Server) sameOriginRequest(r *http.Request) bool {
	if s == nil || r == nil || s.addr == "" || r.URL == nil || r.Host == "" {
		return false
	}
	if !s.allowedHost(r.Host) {
		return false
	}
	if fetchSite := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")); fetchSite != "" {
		if !strings.EqualFold(fetchSite, "same-origin") && !strings.EqualFold(fetchSite, "none") {
			return false
		}
	}

	listenerURL, err := url.Parse(s.addr)
	if err != nil || !strings.EqualFold(listenerURL.Scheme, "http") || listenerURL.Host == "" {
		return false
	}
	listenerHost, listenerPort, err := net.SplitHostPort(listenerURL.Host)
	if err != nil {
		return false
	}
	requestHost, requestPort, err := net.SplitHostPort(r.Host)
	if err != nil || requestPort != listenerPort || !exactLoopbackName(requestHost) || !exactLoopbackName(listenerHost) {
		return false
	}

	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return false
	}

	if fetchSite := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")); fetchSite != "" {
		if !strings.EqualFold(fetchSite, "same-origin") && !strings.EqualFold(fetchSite, "none") {
			return false
		}
	}

	u, err := url.Parse(origin)
	if err != nil || !strings.EqualFold(u.Scheme, "http") || u.Host == "" {
		return false
	}
	if u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if u.Path != "" && u.Path != "/" {
		return false
	}
	if !sameExactLoopbackHostPort(u.Host, r.Host) {
		return false
	}

	if referer := strings.TrimSpace(r.Header.Get("Referer")); referer != "" {
		ru, err := url.Parse(referer)
		if err != nil || !strings.EqualFold(ru.Scheme, "http") || ru.Host == "" {
			return false
		}
		if ru.User != nil || ru.Opaque != "" || ru.Fragment != "" {
			return false
		}
		if !sameExactLoopbackHostPort(ru.Host, r.Host) {
			return false
		}
	}

	return true
}

func sameExactLoopbackHostPort(a, b string) bool {
	aHost, aPort, err := net.SplitHostPort(a)
	if err != nil || !exactLoopbackName(aHost) {
		return false
	}
	bHost, bPort, err := net.SplitHostPort(b)
	if err != nil || !exactLoopbackName(bHost) {
		return false
	}
	return aPort == bPort && strings.EqualFold(aHost, bHost)
}

// handleRoot serves the home page.
func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	s.renderPage(w, "/")
}

// handlePage serves any of the embedded static HTML pages.
func (s *Server) handlePage(w http.ResponseWriter, r *http.Request) {
	if _, ok := pageTemplates[r.URL.Path]; !ok {
		http.NotFound(w, r)
		return
	}
	s.renderPage(w, r.URL.Path)
}

// renderPage writes an embedded HTML page with the correct content type.
func (s *Server) renderPage(w http.ResponseWriter, path string) {
	name, ok := pageTemplates[path]
	if !ok {
		http.NotFound(w, nil)
		return
	}
	body, err := webAssets.ReadFile(name)
	if err != nil {
		http.Error(w, "page unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; script-src 'self'; connect-src 'self'; img-src 'self' data:; form-action 'none'; base-uri 'none'; frame-ancestors 'none'")
	_, _ = w.Write(body)
}

// handleAsset serves the embedded CSS/JS assets. Only files under assets/ are
// reachable and only with an exact content type.
func (s *Server) handleAsset(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if !strings.HasPrefix(name, "assets/") || strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	body, err := webAssets.ReadFile(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	switch {
	case strings.HasSuffix(name, ".css"):
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case strings.HasSuffix(name, ".js"):
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	default:
		http.NotFound(w, r)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}

func (s *Server) killSwitchActive() bool {
	if s.daemon != nil {
		return s.daemon.KillSwitch()
	}
	return false
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"ok": true, "address": s.addr, "posture": "local-first-read-only", "kill_switch": s.killSwitchActive()})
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
	if err := strictJSONDecode(r.Body, &req, 4<<20); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if req.Message == "" {
		http.Error(w, "empty message", http.StatusBadRequest)
		return
	}
	if s.chat == nil {
		http.Error(w, "chat unavailable", http.StatusServiceUnavailable)
		return
	}
	system := `You are AGY Host Assistant. Local-first, read-only by default. Never propose shell execution or destructive actions. If you need a tool, respond with JSON: {"capability":"host.status"} using only host.status, discovery.list, taskos.snapshot, report.latest, doctor.check.`
	messages := []chat.Message{{Role: "system", Content: system}, {Role: "user", Content: req.Message}}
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

// killSwitchRequest is deliberately exact: active must be a boolean and the
// only evidence field is approval_evidence. Unknown top-level or nested fields
// are rejected by strictJSONDecode.
type killSwitchRequest struct {
	Active           *bool                       `json:"active"`
	ApprovalEvidence *killSwitchApprovalEvidence `json:"approval_evidence"`
}

// killSwitchApprovalEvidence carries the policy.Approval evidence signals plus
// the security.ApprovalEvidence signature fields in a strictly decoded form.
type killSwitchApprovalEvidence struct {
	Approved             *bool           `json:"approved,omitempty"`
	Admin                *bool           `json:"admin,omitempty"`
	TypedConfirm         string          `json:"typed_confirm,omitempty"`
	At                   string          `json:"at,omitempty"`
	ExplicitConfirmation *bool           `json:"explicit_confirmation,omitempty"`
	ExplicitConfirm      *bool           `json:"explicit_confirm,omitempty"`
	Confirmed            *bool           `json:"confirmed,omitempty"`
	PlanValid            *bool           `json:"plan_valid,omitempty"`
	SignatureValid       *bool           `json:"signature_valid,omitempty"`
	PlanExpired          bool            `json:"plan_expired,omitempty"`
	SignedPlan           json.RawMessage `json:"signed_plan,omitempty"`
	PlanSigned           json.RawMessage `json:"plan_signed,omitempty"`
	Signed               json.RawMessage `json:"signed,omitempty"`
	Plan                 json.RawMessage `json:"plan,omitempty"`
	PlanData             json.RawMessage `json:"plan_data,omitempty"`
	PlanSignature        string          `json:"plan_signature,omitempty"`
	Signature            string          `json:"signature,omitempty"`
	PlanHash             string          `json:"plan_hash,omitempty"`
	ApprovedBy           string          `json:"approved_by,omitempty"`
	PublicKey            string          `json:"public_key,omitempty"`
	ApprovedAt           string          `json:"approved_at,omitempty"`
	ExpiresAt            string          `json:"expires_at,omitempty"`
	Nonce                string          `json:"nonce,omitempty"`
	Timestamp            string          `json:"timestamp,omitempty"`
	Paths                []string        `json:"paths,omitempty"`
	Wildcard             bool            `json:"wildcard,omitempty"`
	Reparse              bool            `json:"reparse,omitempty"`
	CloudSync            bool            `json:"cloud_sync,omitempty"`
}

func (s *Server) handleKillSwitch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.sameOriginRequest(r) {
		http.Error(w, "cross-site mutation rejected", http.StatusForbidden)
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || !strings.EqualFold(mediaType, "application/json") {
		http.Error(w, "content-type must be application/json", http.StatusUnsupportedMediaType)
		return
	}

	var req killSwitchRequest
	if err := strictJSONDecode(r.Body, &req, 1<<20); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if req.Active == nil {
		http.Error(w, "active bool required", http.StatusBadRequest)
		return
	}
	if s.daemon == nil {
		http.Error(w, "daemon kill-switch unavailable", http.StatusServiceUnavailable)
		return
	}
	active := *req.Active
	if err := s.validateKillSwitchEvidence(active, req.ApprovalEvidence); err != nil {
		http.Error(w, "invalid or missing approval evidence", http.StatusForbidden)
		return
	}

	s.approvalMu.Lock()
	defer s.approvalMu.Unlock()

	if err := s.approvalReplay.CheckAndMark(req.ApprovalEvidence.Nonce, time.Now().UTC().Add(security.MaxTokenLifetime)); err != nil {
		http.Error(w, "approval nonce replay or invalid", http.StatusForbidden)
		return
	}

	if err := s.daemon.SetKillSwitch(active); err != nil {
		s.approvalReplay.Remove(req.ApprovalEvidence.Nonce)
		http.Error(w, "daemon kill-switch persistence failed", http.StatusInternalServerError)
		return
	}
	if s.killSwitchActive() != active {
		s.approvalReplay.Remove(req.ApprovalEvidence.Nonce)
		http.Error(w, "daemon kill-switch state verification failed", http.StatusInternalServerError)
		return
	}
	if s.approvals != nil {
		s.approvals.KillSwitch(active)
	}

	writeJSON(w, map[string]any{"kill_switch": s.killSwitchActive()})
}

func validateKillSwitchEvidence(ev *killSwitchApprovalEvidence) error {
	if ev == nil {
		return fmt.Errorf("missing approval evidence")
	}
	if ev.Approved == nil || !*ev.Approved {
		return fmt.Errorf("approval is missing or denied")
	}

	confirmed := ev.Confirmed != nil && *ev.Confirmed
	if !confirmed {
		confirmed = ev.ExplicitConfirm != nil && *ev.ExplicitConfirm
	}
	if !confirmed {
		confirmed = ev.ExplicitConfirmation != nil && *ev.ExplicitConfirmation
	}
	if !confirmed {
		return fmt.Errorf("explicit confirmation required")
	}
	if ev.PlanValid == nil || !*ev.PlanValid {
		return fmt.Errorf("signed plan is invalid")
	}
	if ev.SignatureValid == nil || !*ev.SignatureValid {
		return fmt.Errorf("signed plan signature is invalid")
	}
	if ev.PlanExpired {
		return fmt.Errorf("signed plan expired")
	}
	if ev.Wildcard || ev.Reparse || ev.CloudSync {
		return fmt.Errorf("unsafe kill-switch evidence")
	}
	if ev.PlanHash == "" || ev.Signature == "" || ev.PublicKey == "" || ev.ApprovedBy == "" || ev.ApprovedAt == "" || ev.Nonce == "" || ev.Timestamp == "" {
		return fmt.Errorf("incomplete signed approval evidence")
	}

	action := policy.Action{Name: "kill-switch", Tier: policy.Tier2ExplicitConfirm}
	approvedAt, err := time.Parse(time.RFC3339Nano, ev.ApprovedAt)
	if err != nil {
		return fmt.Errorf("invalid approval timestamp")
	}
	ap := policy.Approval{
		Action:               "kill-switch",
		Approved:             true,
		ExplicitConfirmation: true,
		ExplicitConfirm:      true,
		Confirmed:            true,
		PlanValid:            true,
		SignatureValid:       true,
		Signature:            ev.Signature,
		PlanHash:             ev.PlanHash,
		At:                   approvedAt,
		Paths:                ev.Paths,
		Wildcard:             ev.Wildcard,
		Reparse:              ev.Reparse,
		CloudSync:            ev.CloudSync,
	}
	if ev.ExpiresAt != "" {
		expires, err := time.Parse(time.RFC3339Nano, ev.ExpiresAt)
		if err != nil {
			return fmt.Errorf("invalid approval expiry")
		}
		ap.ExpiresAt = expires
	}
	return policy.Evaluate(action, ap, false)
}

func (s *Server) validateKillSwitchEvidence(active bool, ev *killSwitchApprovalEvidence) error {
	if err := validateKillSwitchEvidence(ev); err != nil {
		return err
	}
	if s.approvalReplay == nil {
		return fmt.Errorf("approval replay store unavailable")
	}
	if err := verifySignedKillSwitchEvidence(active, ev); err != nil {
		return err
	}
	return nil
}

// verifySignedKillSwitchEvidence verifies security.ApprovalEvidence against
// the pinned public keys exposed by the security package.
func verifySignedKillSwitchEvidence(active bool, ev *killSwitchApprovalEvidence) error {
	evidence := &security.ApprovalEvidence{
		PlanHash:   ev.PlanHash,
		Signature:  ev.Signature,
		PublicKey:  ev.PublicKey,
		ApprovedBy: ev.ApprovedBy,
		ApprovedAt: ev.ApprovedAt,
	}
	if evidence.PlanHash == "" || evidence.Signature == "" || evidence.PublicKey == "" || evidence.ApprovedBy == "" || evidence.ApprovedAt == "" {
		return fmt.Errorf("incomplete signed approval evidence")
	}

	approvedAt, err := time.Parse(time.RFC3339Nano, evidence.ApprovedAt)
	if err != nil {
		return fmt.Errorf("invalid signed approval timestamp")
	}
	now := time.Now().UTC()
	if approvedAt.After(now) || now.Sub(approvedAt) > policy.MaxApprovalAge {
		return fmt.Errorf("signed approval timestamp out of range")
	}

	publicBytes, err := decodeBase64Key(evidence.PublicKey)
	if err != nil {
		return err
	}
	if len(publicBytes) != ed25519.PublicKeySize {
		return fmt.Errorf("invalid public key length")
	}
	publicKey := ed25519.PublicKey(publicBytes)
	pinned := false
	for _, key := range security.ApprovedPublicKeyList() {
		if bytes.Equal(publicKey, key) {
			pinned = true
			break
		}
	}
	if !pinned {
		return fmt.Errorf("public key not pinned")
	}

	signatureBytes, err := decodeBase64Signature(evidence.Signature)
	if err != nil || len(signatureBytes) != ed25519.SignatureSize {
		return fmt.Errorf("invalid signature encoding")
	}
	if ev.Nonce == "" {
		return fmt.Errorf("signed evidence requires nonce")
	}
	if len(ev.Nonce) < security.MinNonceLength || len(ev.Nonce) > security.MaxNonceLength {
		return fmt.Errorf("invalid signed evidence nonce")
	}
	if ev.Timestamp == "" {
		return fmt.Errorf("signed evidence requires timestamp")
	}
	timestampValue := ev.Timestamp
	requestTime, err := time.Parse(time.RFC3339Nano, timestampValue)
	if err != nil {
		return fmt.Errorf("invalid signed evidence timestamp")
	}
	if requestTime.After(now) || now.Sub(requestTime) > policy.MaxApprovalAge {
		return fmt.Errorf("signed evidence timestamp out of range")
	}
	message, err := json.Marshal(struct {
		PlanHash   string    `json:"plan_hash"`
		Capability string    `json:"capability"`
		Active     bool      `json:"active"`
		ApprovedBy string    `json:"approved_by"`
		ApprovedAt time.Time `json:"approved_at"`
		Nonce      string    `json:"nonce"`
		Timestamp  time.Time `json:"timestamp"`
	}{PlanHash: evidence.PlanHash, Capability: "kill-switch", Active: active, ApprovedBy: evidence.ApprovedBy, ApprovedAt: approvedAt, Nonce: ev.Nonce, Timestamp: requestTime})
	if err != nil {
		return err
	}
	if !ed25519.Verify(publicKey, message, signatureBytes) {
		return fmt.Errorf("invalid signature")
	}
	return nil
}

func decodeBase64Key(value string) ([]byte, error) {
	b, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		b, err = base64.URLEncoding.DecodeString(value)
	}
	if err != nil {
		return nil, fmt.Errorf("invalid public key encoding")
	}
	return b, nil
}

func decodeBase64Signature(value string) ([]byte, error) {
	b, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		b, err = base64.URLEncoding.DecodeString(value)
	}
	if err != nil {
		return nil, fmt.Errorf("invalid signature encoding")
	}
	return b, nil
}

func strictJSONDecode(r io.Reader, dst any, maxBytes int64) error {
	b, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return err
	}
	if int64(len(b)) > maxBytes {
		return fmt.Errorf("JSON body exceeds byte limit")
	}

	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("multiple JSON values")
		}
		return err
	}

	dupDec := json.NewDecoder(bytes.NewReader(b))
	duplicate, err := hasDuplicateJSONKey(dupDec)
	if err != nil {
		return err
	}
	if duplicate {
		return fmt.Errorf("duplicate JSON key")
	}
	return nil
}

func hasDuplicateJSONKey(dec *json.Decoder) (bool, error) {
	tok, err := dec.Token()
	if err != nil {
		return false, err
	}
	switch delim := tok.(type) {
	case json.Delim:
		switch delim {
		case '{':
			seen := make(map[string]struct{})
			for dec.More() {
				k, err := dec.Token()
				if err != nil {
					return false, err
				}
				key, ok := k.(string)
				if !ok {
					return false, fmt.Errorf("invalid JSON object key")
				}
				if _, exists := seen[key]; exists {
					return true, nil
				}
				seen[key] = struct{}{}
				duplicate, err := hasDuplicateJSONKey(dec)
				if err != nil {
					return false, err
				}
				if duplicate {
					return true, nil
				}
			}
			_, err = dec.Token()
			return false, err
		case '[':
			for dec.More() {
				duplicate, err := hasDuplicateJSONKey(dec)
				if err != nil {
					return false, err
				}
				if duplicate {
					return true, nil
				}
			}
			_, err = dec.Token()
			return false, err
		}
	}
	return false, nil
}

func (s *Server) handleCapabilities(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, integrations.WellKnownCapabilities())
}

// handleIntegrations lists the registered local adapters.
func (s *Server) handleIntegrations(w http.ResponseWriter, r *http.Request) {
	if s.integrations == nil {
		writeJSON(w, map[string]any{"adapters": []string{}})
		return
	}
	writeJSON(w, map[string]any{"adapters": s.integrations.Registry().ListAdapters()})
}

// handleIntegrationCapabilities returns cached capabilities for local adapters.
func (s *Server) handleIntegrationCapabilities(w http.ResponseWriter, r *http.Request) {
	if s.integrations == nil {
		http.Error(w, "integrations unavailable", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, map[string]any{
		"capabilities": s.integrations.ListAllCapabilities(),
		"updated":      s.integrations.LastUpdate(),
	})
}

// handleIntegrationRefresh re-probes every local adapter. It is a Tier 1
// operation because it performs outbound (loopback-only) network activity.
func (s *Server) handleIntegrationRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.sameOriginRequest(r) {
		http.Error(w, "cross-site mutation rejected", http.StatusForbidden)
		return
	}
	if s.integrations == nil {
		http.Error(w, "integrations unavailable", http.StatusServiceUnavailable)
		return
	}
	if err := s.integrations.RefreshCapabilities(r.Context()); err != nil {
		http.Error(w, "refresh failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{
		"status":  "refreshed",
		"updated": s.integrations.LastUpdate(),
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_ = json.NewEncoder(w).Encode(v)
}
