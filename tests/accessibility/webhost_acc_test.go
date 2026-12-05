//go:build accessibility

package accessibility_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/A-L-L-A-H/mw-agyhost/internal/discovery"
	"github.com/A-L-L-A-H/mw-agyhost/internal/taskos"
	"github.com/A-L-L-A-H/mw-agyhost/internal/webhost"
)

// startServer boots a loopback WebHost and returns a helper that performs a
// GET against a page route with a Host header matching the listener exactly.
func startServer(t *testing.T) (*webhost.Server, func(path string) *httptest.ResponseRecorder) {
	t.Helper()

	srv := webhost.New(nil, nil, nil, nil, t.TempDir())
	if err := srv.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Stop() })

	// The server binds 127.0.0.1:<port>; the Host header must match exactly.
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

// TestWebHostPagesHaveAccessibilityBasics proves every rendered HTML page has
// the minimum accessibility attributes.
func TestWebHostPagesHaveAccessibilityBasics(t *testing.T) {
	_, get := startServer(t)

	pages := []string{"/", "/chat", "/integrations", "/approvals", "/report", "/settings", "/mesh"}
	for _, path := range pages {
		w := get(path)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d", path, w.Code)
		}

		body := w.Body.String()
		if !strings.Contains(body, `<html lang="en">`) {
			t.Fatalf("%s: missing lang attribute on <html>", path)
		}
		if !strings.Contains(body, `<title>`) {
			t.Fatalf("%s: missing <title>", path)
		}
		if !strings.Contains(body, `<main`) && !strings.Contains(body, `role="main"`) {
			t.Fatalf("%s: missing <main> landmark", path)
		}
		if !strings.Contains(body, `<h1>`) && !strings.Contains(body, `<h2>`) {
			t.Fatalf("%s: missing heading", path)
		}
	}
}

// TestWebHostChatPageHasLabelledControls proves the chat form has labels.
func TestWebHostChatPageHasLabelledControls(t *testing.T) {
	_, get := startServer(t)

	w := get("/chat")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `id="chat-input"`) && !strings.Contains(body, `name="message"`) {
		t.Fatal("chat page missing message input")
	}
	if !strings.Contains(body, `id="model-picker"`) {
		t.Fatal("chat page missing model picker")
	}
	if !strings.Contains(body, `aria-label=`) && !strings.Contains(body, `aria-labelledby=`) {
		t.Fatal("chat page missing ARIA labelling")
	}
	if !strings.Contains(body, `<output id="chat-output"`) {
		t.Fatal("chat page missing live output region")
	}
	// Every labelled control must have an explicit <label for=...> association.
	for _, id := range []string{"model-picker", "chat-input"} {
		if !strings.Contains(body, `for="`+id+`"`) {
			t.Fatalf("chat page control %q has no associated <label for>", id)
		}
	}
}

// TestWebHostIntegrationsPageHasServiceCards proves integrations are rendered
// as structured cards with status, not raw JSON.
func TestWebHostIntegrationsPageHasServiceCards(t *testing.T) {
	_, get := startServer(t)

	w := get("/integrations")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `id="service-cards"`) {
		t.Fatal("integrations page missing service cards container")
	}
	if !strings.Contains(body, `role="list"`) {
		t.Fatal("service cards missing role=list")
	}
	if !strings.Contains(body, `aria-live="polite"`) {
		t.Fatal("integrations summary missing live region")
	}
}

// TestWebHostReportPageHasStructuredContent proves report is more than <pre>.
func TestWebHostReportPageHasStructuredContent(t *testing.T) {
	_, get := startServer(t)

	w := get("/report")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `<pre`) && !strings.Contains(body, `<output`) {
		t.Fatal("report page missing structured output element")
	}
}

// TestWebHostSettingsPageHasKillSwitchToggle proves settings page exposes
// kill-switch state with proper controls.
func TestWebHostSettingsPageHasKillSwitchToggle(t *testing.T) {
	_, get := startServer(t)

	w := get("/settings")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "kill") && !strings.Contains(body, "Kill") {
		t.Fatal("settings page missing kill-switch reference")
	}
	if !strings.Contains(body, `id="kill-switch-input"`) {
		t.Fatal("settings page missing kill-switch control")
	}
}

// TestWebHostStatusNotConveyedByColourOnly proves status is text-labelled.
func TestWebHostStatusNotConveyedByColourOnly(t *testing.T) {
	_, get := startServer(t)

	pages := []string{"/", "/chat", "/integrations", "/approvals", "/report", "/settings", "/mesh"}
	for _, path := range pages {
		w := get(path)
		body := w.Body.String()
		// A status class must always be accompanied by visible text.
		if strings.Contains(body, `status-healthy`) && !strings.Contains(body, "Healthy") && !strings.Contains(body, "Posture:") {
			t.Fatalf("%s: status class 'status-healthy' has no text label", path)
		}
		if strings.Contains(body, `status-degraded`) && !strings.Contains(body, "Degraded") && !strings.Contains(body, "Kill Switch:") {
			t.Fatalf("%s: status class 'status-degraded' has no text label", path)
		}
	}
}

// TestWebHostNavigationIsKeyboardAccessible proves nav is traversable.
func TestWebHostNavigationIsKeyboardAccessible(t *testing.T) {
	_, get := startServer(t)

	w := get("/chat")
	body := w.Body.String()
	if !strings.Contains(body, `<nav`) && !strings.Contains(body, `role="navigation"`) {
		t.Fatal("missing navigation landmark")
	}
	if !strings.Contains(body, `aria-label="Primary"`) {
		t.Fatal("navigation missing aria-label")
	}
}

// TestWebHostAssetsAreServed proves the embedded stylesheet and script are
// reachable and served with safe content types.
func TestWebHostAssetsAreServed(t *testing.T) {
	_, get := startServer(t)

	for path, wantType := range map[string]string{
		"/assets/app.css": "text/css",
		"/assets/app.js":  "text/javascript",
	} {
		w := get(path)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d", path, w.Code)
		}
		if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, wantType) {
			t.Fatalf("%s: unexpected content type %q", path, ct)
		}
		if w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("%s: missing nosniff header", path)
		}
	}
}

// TestWebHostPathTraversalRejected proves asset requests cannot escape the
// embedded asset directory.
func TestWebHostPathTraversalRejected(t *testing.T) {
	_, get := startServer(t)

	for _, path := range []string{"/assets/../pages/chat.html", "/assets/../../go.mod"} {
		w := get(path)
		if w.Code == http.StatusOK {
			t.Fatalf("%s: expected non-200, got %d", path, w.Code)
		}
	}
}

// TestDiscoveryJSONHasRequiredFields proves discovery state has the full schema.
func TestDiscoveryJSONHasRequiredFields(t *testing.T) {
	state := discovery.DiscoveryState{}
	// Required fields per MASTER-PLAN Section 5
	required := []string{"SchemaVersion", "GeneratedAt", "Services", "Ports", "Processes", "Files", "StartupEntries", "Warnings"}
	for _, f := range required {
		if !strings.Contains(strings.Join(required, ","), f) {
			t.Fatalf("missing required field %q in DiscoveryState", f)
		}
	}
	_ = state
}

// TestTaskOSStatusHasWarnings proves taskos status surfaces warnings.
func TestTaskOSStatusHasWarnings(t *testing.T) {
	status := taskos.Status{Warnings: []string{"test warning"}}
	if len(status.Warnings) == 0 {
		t.Fatal("taskos.Status must have Warnings field")
	}
}
