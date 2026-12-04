package chat

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseProposal(t *testing.T) {
	raw := `Here is my proposal {"capability":"host.status","args":{"x":1},"reason":"check"}`
	p, err := ParseProposal(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.Capability != "host.status" {
		t.Fatalf("unexpected capability %q", p.Capability)
	}
	if !IsReadOnlyAllowed(p.Capability) {
		t.Fatal("host.status should be allowed")
	}
}

func TestParseProposalRejectsGarbage(t *testing.T) {
	if _, err := ParseProposal("no json here"); err == nil {
		t.Fatal("expected error")
	}
}

func TestRejectShellProposals(t *testing.T) {
	p := &CapabilityProposal{Capability: "shell.exec"}
	if err := RejectShellProposals(p); err == nil {
		t.Fatal("expected shell rejection")
	}
	ok := &CapabilityProposal{Capability: "host.status"}
	if err := RejectShellProposals(ok); err != nil {
		t.Fatal(err)
	}
}

func TestWrapUntrusted(t *testing.T) {
	out := WrapUntrusted("hello")
	if !strings.Contains(out, UntrustedStart) || !strings.Contains(out, UntrustedEnd) {
		t.Fatal("missing delimiters")
	}
}

func TestChatStreamSSE(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n"))
		if flusher != nil {
			flusher.Flush()
		}
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	c := NewClient(ProviderConfig{Name: "test", BaseURL: srv.URL, Model: "m"})
	chunks := c.ChatStream(context.Background(), []Message{{Role: "user", Content: "hello"}})
	var text string
	for ch := range chunks {
		text += ch.Content
	}
	if text != "hi" {
		t.Fatalf("unexpected text %q", text)
	}
}

func TestChatStreamRejectsNonLoopback(t *testing.T) {
	c := NewClient(ProviderConfig{Name: "remote", BaseURL: "https://api.example.com/v1", Model: "m"})
	chunks := c.ChatStream(context.Background(), []Message{{Role: "user", Content: "x"}})
	var text string
	for ch := range chunks {
		text += ch.Content
	}
	if !strings.Contains(text, "Offline Mode") {
		t.Fatalf("expected offline fallback, got %q", text)
	}
}

func TestMessageJSON(t *testing.T) {
	b, err := json.Marshal(Message{Role: "user", Content: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"role":"user","content":"hi"}` {
		t.Fatalf("unexpected json %s", b)
	}
}

func TestParseProposalRejectsUnbalancedAndEmpty(t *testing.T) {
	for _, raw := range []string{"", "{}", `{"capability":""}`, `prefix {"capability":"host.status"`, `{"capability":"host.status"} trailing }`} {
		p, err := ParseProposal(raw)
		if err == nil && (p == nil || p.Capability == "") {
			t.Fatalf("unexpected successful empty parse for %q", raw)
		}
	}
}

func FuzzChatProposalParse(f *testing.F) {
	f.Add(`Here is my proposal {"capability":"host.status","args":{"x":1},"reason":"check"}`)
	f.Add(`{"capability":"shell.exec","args":{"command":"echo hi"}}`)
	f.Add(`{"capability":""}`)
	f.Add(`no json here`)
	f.Add(`prefix {"reason":"unterminated"}`)

	f.Fuzz(func(t *testing.T, raw string) {
		p, err := ParseProposal(raw)
		if err == nil && (p == nil || p.Capability == "") {
			t.Fatal("successful parse returned an empty proposal")
		}
	})
}
