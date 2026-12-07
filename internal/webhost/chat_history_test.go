package webhost

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestChatSessionsUpsertByConversationID(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	mgr := &chatSessionMgr{}

	first := Session{ConversationID: "c1", Model: "m1", Backend: "magpie", URL: "http://127.0.0.1:3425/v1", Port: 3425}
	if err := mgr.AddSession(first); err != nil {
		t.Fatalf("AddSession first: %v", err)
	}
	second := Session{ConversationID: "c1", Model: "m2", Backend: "magpie", URL: "http://127.0.0.1:3425/v1", Port: 3425}
	if err := mgr.AddSession(second); err != nil {
		t.Fatalf("AddSession second: %v", err)
	}

	sessions := mgr.Sessions()
	if len(sessions) != 1 {
		t.Fatalf("expected one session per conversation ID, got %d", len(sessions))
	}
	if sessions[0].Model != "m2" {
		t.Fatalf("expected upsert to keep the newest model, got %q", sessions[0].Model)
	}
	if sessions[0].CreatedAt == "" || sessions[0].LastAccessed == "" {
		t.Fatalf("expected timestamps to be filled in, got %+v", sessions[0])
	}

	loaded := LoadSessions()
	if len(loaded) != 1 || loaded[0].Model != "m2" {
		t.Fatalf("expected persisted upsert, got %+v", loaded)
	}
}

func TestChatSessionsCapAndRedact(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	mgr := &chatSessionMgr{}

	for i := 0; i < maxChatSessions+5; i++ {
		conf := Session{
			ConversationID: fmt.Sprintf("c%02d", i),
			Model:          "m",
			URL:            "http://127.0.0.1:11434/v1?token=super-secret-value",
		}
		if err := mgr.AddSession(conf); err != nil {
			t.Fatalf("AddSession %d: %v", i, err)
		}
	}

	sessions := mgr.Sessions()
	if len(sessions) != maxChatSessions {
		t.Fatalf("expected cap of %d sessions, got %d", maxChatSessions, len(sessions))
	}
	if sessions[0].ConversationID != "c05" {
		t.Fatalf("expected oldest entries dropped first, first is %q", sessions[0].ConversationID)
	}
	for _, s := range sessions {
		if strings.Contains(s.URL, "super-secret-value") {
			t.Fatalf("secret survived in memory: %q", s.URL)
		}
	}

	raw, err := os.ReadFile(chatHistoryFile())
	if err != nil {
		t.Fatalf("read history file: %v", err)
	}
	if strings.Contains(string(raw), "super-secret-value") {
		t.Fatal("secret survived in the JSONL history file")
	}
	if !strings.Contains(string(raw), "[REDACTED]") {
		t.Fatalf("expected redaction marker in history file, got %q", string(raw))
	}
}

func TestChatSessionsRemove(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	mgr := &chatSessionMgr{}
	if err := mgr.AddSession(Session{ConversationID: "keep", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	if err := mgr.AddSession(Session{ConversationID: "drop", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	if err := mgr.RemoveSession("drop"); err != nil {
		t.Fatalf("RemoveSession: %v", err)
	}
	sessions := mgr.Sessions()
	if len(sessions) != 1 || sessions[0].ConversationID != "keep" {
		t.Fatalf("unexpected sessions after remove: %+v", sessions)
	}
	loaded := LoadSessions()
	if len(loaded) != 1 || loaded[0].ConversationID != "keep" {
		t.Fatalf("unexpected persisted sessions after remove: %+v", loaded)
	}
}

func TestRedactSecretValues(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"query token", "http://127.0.0.1:1/v1?token=abc123&x=1", "http://127.0.0.1:1/v1?token=[REDACTED]&x=1"},
		{"json api key", `{"api_key":"sk-live-123"}`, `{"api_key":"[REDACTED]"}`},
		{"bearer", "Authorization: Bearer abc.def.ghi", "Authorization: Bearer [REDACTED]"},
		{"benign", "http://127.0.0.1:11434/v1", "http://127.0.0.1:11434/v1"},
		{"empty", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := RedactSecretValues(tc.in); got != tc.want {
				t.Fatalf("RedactSecretValues(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
