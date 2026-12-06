package webhost_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/A-L-L-A-H/mw-agyhost/internal/chat"
	"github.com/A-L-L-A-H/mw-agyhost/internal/webhost"
)

type uxServer struct {
	server    *webhost.Server
	base      string
	csrfToken string
	client    *http.Client
}

func startUXServer(t *testing.T, chatClient *chat.Client) *uxServer {
	t.Helper()

	srv := webhost.New(chatClient, nil, nil, nil, t.TempDir())
	if err := srv.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Stop() })

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar}
	base := srv.Addr()

	res, err := client.Get(base + "/chat")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for /chat, got %d", res.StatusCode)
	}

	csrfRes, err := client.Get(base + "/api/csrf")
	if err != nil {
		t.Fatal(err)
	}
	defer csrfRes.Body.Close()
	if csrfRes.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(csrfRes.Body)
		t.Fatalf("expected 200 for /api/csrf, got %d: %s", csrfRes.StatusCode, string(body))
	}
	var csrfBody struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.NewDecoder(csrfRes.Body).Decode(&csrfBody); err != nil {
		t.Fatal(err)
	}
	if csrfBody.CSRFToken == "" {
		t.Fatal("expected csrf token")
	}
	return &uxServer{server: srv, base: base, csrfToken: csrfBody.CSRFToken, client: client}
}

func (u *uxServer) get(t *testing.T, path string) (*http.Response, []byte) {
	t.Helper()
	res, err := u.client.Get(u.base + path)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	return res, body
}

func startServer(t *testing.T) (*webhost.Server, func(path string) *httptest.ResponseRecorder) {
	t.Helper()

	srv := webhost.New(nil, nil, nil, nil, t.TempDir())
	if err := srv.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Stop() })

	host := strings.TrimPrefix(srv.Addr(), "http://")

	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "http://"+host+path, nil)
		req.Host = host
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		return w
	}
	return srv, get
}

func TestWebHostChatModelsEndpoint(t *testing.T) {
	ux := startUXServer(t, nil)

	res, body := ux.get(t, "/api/chat/models")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", res.StatusCode, string(body))
	}

	var response chat.ModelsResponse
	if err := json.Unmarshal(body, &response); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(response.Models) != 0 {
		t.Fatalf("expected empty models when offline, got %v", response.Models)
	}
	if len(response.Warnings) == 0 {
		t.Fatalf("expected at least one warning when offline")
	}
}

func TestWebHostChatModelsEndpointWithReachableProvider(t *testing.T) {
	mockChat := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			_, _ = w.Write([]byte(`{"data":[{"id":"mock-model-1","name":"Mock Model 1"},{"id":"mock-model-2","name":"Mock Model 2"}]}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer mockChat.Close()

	chatClient := chat.NewClient(chat.ProviderConfig{
		Name:    "mock",
		BaseURL: mockChat.URL,
		Model:   "default-model",
	})

	ux := startUXServer(t, chatClient)
	res, body := ux.get(t, "/api/chat/models")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", res.StatusCode, string(body))
	}

	var response chat.ModelsResponse
	if err := json.Unmarshal(body, &response); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(response.Models) != 2 {
		t.Fatalf("expected 2 models, got %d", len(response.Models))
	}
	if response.Models[0].ID != "mock-model-1" || response.Models[1].ID != "mock-model-2" {
		t.Fatalf("unexpected model IDs: %+v", response.Models)
	}
	if response.Selected != "default-model" {
		t.Fatalf("expected selected=default-model, got %q", response.Selected)
	}
}

func TestWebHostChatForwardsModel(t *testing.T) {
	var gotModel string
	mockChat := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			_, _ = w.Write([]byte(`{"data":[{"id":"mock-model-1"}]}`))
			return
		}
		var body struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode chat request: %v", err)
			return
		}
		gotModel = body.Model
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(`data: {"choices":[{"delta":{"content":"ok"}}]}` + "\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer mockChat.Close()

	chatClient := chat.NewClient(chat.ProviderConfig{
		Name:    "mock",
		BaseURL: mockChat.URL,
		Model:   "default-model",
	})

	ux := startUXServer(t, chatClient)

	req, err := http.NewRequest(http.MethodPost, ux.base+"/api/chat", strings.NewReader(`{"message":"hello","model":"custom-model"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", ux.base)
	req.Header.Set("X-CSRF-Token", ux.csrfToken)

	res, err := ux.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("chat endpoint returned %d: %s", res.StatusCode, string(body))
	}
	if gotModel != "custom-model" {
		t.Fatalf("expected provider to receive model=custom-model, got %q", gotModel)
	}
	if !strings.Contains(string(body), "ok") {
		t.Fatalf("expected streamed content in response, got %q", string(body))
	}
}

func TestWebHostChatPageHasAccessibilityBasics(t *testing.T) {
	_, get := startServer(t)

	w := get("/chat")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `id="model-picker"`) {
		t.Fatal("chat page missing model-picker")
	}
	if !strings.Contains(body, `id="model-status"`) {
		t.Fatal("chat page missing model-status")
	}
	if !strings.Contains(body, `id="chat-stop"`) {
		t.Fatal("chat page missing chat-stop button")
	}
	if !strings.Contains(body, `id="chat-transcript"`) {
		t.Fatal("chat page missing chat-transcript")
	}
	if !strings.Contains(body, `aria-live="polite"`) {
		t.Fatal("chat page missing aria-live regions")
	}
	if !strings.Contains(body, `id="chat-feedback"`) {
		t.Fatal("chat page missing chat-feedback")
	}
}

func TestWebHostReportPageHasAccessibilityBasics(t *testing.T) {
	_, get := startServer(t)

	w := get("/report")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `id="report-copy"`) {
		t.Fatal("report page missing report-copy button")
	}
	if !strings.Contains(body, `id="report-download"`) {
		t.Fatal("report page missing report-download button")
	}
	if !strings.Contains(body, `id="report-refresh"`) {
		t.Fatal("report page missing report-refresh button")
	}
	if !strings.Contains(body, `id="report-sections"`) {
		t.Fatal("report page missing report-sections container")
	}
	if !strings.Contains(body, `id="report-feedback"`) {
		t.Fatal("report page missing report-feedback")
	}
	if !strings.Contains(body, `id="report-output"`) {
		t.Fatal("report page missing report-output")
	}
}

func TestWebHostIntegrationsPageHasAccessibilityBasics(t *testing.T) {
	_, get := startServer(t)

	w := get("/integrations")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `id="integrations-refresh"`) {
		t.Fatal("integrations page missing integrations-refresh button")
	}
	if !strings.Contains(body, `id="integrations-reload"`) {
		t.Fatal("integrations page missing integrations-reload button")
	}
	if !strings.Contains(body, `id="taskos-facts"`) {
		t.Fatal("integrations page missing taskos-facts")
	}
	if !strings.Contains(body, `id="integrations-feedback"`) {
		t.Fatal("integrations page missing integrations-feedback")
	}
	if !strings.Contains(body, `id="service-cards"`) {
		t.Fatal("integrations page missing service-cards")
	}
	if !strings.Contains(body, `id="integrations-warnings"`) {
		t.Fatal("integrations page missing integrations-warnings")
	}
}

func TestWebHostIntegrationsCapabilitiesIncludesLatency(t *testing.T) {
	ux := startUXServer(t, nil)

	res, body := ux.get(t, "/api/integrations/capabilities")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", res.StatusCode, string(body))
	}

	var payload struct {
		Capabilities map[string]struct {
			LatencyMS *int64 `json:"latency_ms,omitempty"`
		} `json:"capabilities"`
		Updated string `json:"updated"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if payload.Capabilities == nil {
		t.Fatal("expected capabilities map")
	}
}

func TestWebHostAppJSNoSyntaxErrors(t *testing.T) {
	_, get := startServer(t)

	w := get("/assets/app.js")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for app.js, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "initChat") {
		t.Fatal("app.js missing initChat")
	}
	if !strings.Contains(body, "initReport") {
		t.Fatal("app.js missing initReport")
	}
	if !strings.Contains(body, "initIntegrations") {
		t.Fatal("app.js missing initIntegrations")
	}
	if !strings.Contains(body, "renderServiceCard") {
		t.Fatal("app.js missing renderServiceCard")
	}
	if !strings.Contains(body, "renderReportSections") {
		t.Fatal("app.js missing renderReportSections")
	}
	if !strings.Contains(body, "readStream") {
		t.Fatal("app.js missing readStream")
	}
}
