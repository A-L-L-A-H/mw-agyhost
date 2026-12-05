package integrations

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdapterRegistryDefaultsAreLoopbackOnly(t *testing.T) {
	reg := NewAdapterRegistry()
	names := reg.ListAdapters()
	if len(names) == 0 {
		t.Fatal("expected default adapters")
	}
	for _, name := range names {
		adapter, ok := reg.GetAdapter(name)
		if !ok {
			t.Fatalf("adapter %q missing", name)
		}
		if !strings.HasPrefix(adapter.BaseURL, "http://127.0.0.1:") {
			t.Fatalf("adapter %q is not loopback-only: %s", name, adapter.BaseURL)
		}
		if adapter.Port() == 0 {
			t.Fatalf("adapter %q has invalid port", name)
		}
	}
}

func TestListAdaptersIsSorted(t *testing.T) {
	reg := NewAdapterRegistry()
	names := reg.ListAdapters()
	for i := 1; i < len(names); i++ {
		if names[i-1] > names[i] {
			t.Fatalf("adapters not sorted: %v", names)
		}
	}
}

func TestAdapterListModelsOpenAICompat(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]string{{"id": "model-a"}, {"id": "model-b"}},
		})
	}))
	defer srv.Close()

	reg := &AdapterRegistry{adapters: map[string]*Adapter{}}
	reg.adapters["lmstudio"] = &Adapter{
		Name:       "lmstudio",
		BaseURL:    srv.URL,
		ModelsPath: "/v1/models",
		ChatPath:   "/v1/chat/completions",
		Client:     srv.Client(),
	}

	models, err := reg.adapters["lmstudio"].ListModels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 2 || models[0] != "model-a" {
		t.Fatalf("unexpected models: %v", models)
	}
}

func TestAdapterListModelsOllama(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"models": []map[string]string{{"name": "llama3"}},
		})
	}))
	defer srv.Close()

	adapter := &Adapter{
		Name:       "ollama",
		BaseURL:    srv.URL,
		ModelsPath: "/api/tags",
		Client:     srv.Client(),
	}
	models, err := adapter.ListModels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 || models[0] != "llama3" {
		t.Fatalf("unexpected models: %v", models)
	}
}

func TestAdapterHealthCheckDetectsFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	adapter := &Adapter{
		Name:       "test",
		BaseURL:    srv.URL,
		HealthPath: "/health",
		Client:     srv.Client(),
	}
	if err := adapter.HealthCheck(context.Background()); err == nil {
		t.Fatal("expected health check failure")
	}
}

func TestMCPHubRefreshAndLookup(t *testing.T) {
	reg := &AdapterRegistry{adapters: map[string]*Adapter{}}
	hub := NewMCPHub(reg)

	if _, ok := hub.GetCapabilities("missing"); ok {
		t.Fatal("expected no capabilities before refresh")
	}
	if err := hub.RefreshCapabilities(context.Background()); err != nil {
		t.Fatal(err)
	}
	if hub.LastUpdate().IsZero() {
		t.Fatal("expected last update timestamp")
	}
	if hub.ShouldRefresh() {
		t.Fatal("fresh hub should not need refresh")
	}
}

func TestWellKnownCapabilitiesShape(t *testing.T) {
	doc := WellKnownCapabilities()
	if doc["posture"] != "local-first-read-only" {
		t.Fatalf("unexpected posture: %v", doc["posture"])
	}
	caps, ok := doc["capabilities"].([]map[string]string)
	if !ok || len(caps) == 0 {
		t.Fatal("expected capability list")
	}
	for _, cap := range caps {
		if cap["name"] == "" || cap["tier"] == "" {
			t.Fatalf("incomplete capability: %v", cap)
		}
	}
}
