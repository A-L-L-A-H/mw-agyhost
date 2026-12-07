package webhost

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// chatSessionMgr manages read/write of chat session history via JSONL.
type chatSessionMgr struct {
	mu       sync.Mutex
	sessions []Session // in-memory cache; loaded from JSONL on Start()
}

// DefaultChatSessionMgr is the global session store.
var DefaultChatSessionMgr = &chatSessionMgr{}

// Start initializes the chat session manager by loading existing sessions from
// the JSONL history file. Must be called before the webhost serves traffic.
func (m *chatSessionMgr) Start(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	sessions := LoadSessions()
	m.sessions = sessions
	fmt.Printf("[webhost] Loaded %d chat sessions from JSONL\n", len(sessions))
	return nil
}

// Stop persists any in-memory changes to the JSONL history file.
// Currently a no-op since AppendSession writes immediately, but kept for symmetry.
func (m *chatSessionMgr) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Persist in-memory sessions (currently no in-memory-only additions)
	return nil
}

// Sessions returns a read-only snapshot of the current chat sessions.
func (m *chatSessionMgr) Sessions() []Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Return a copy to avoid data race
	out := make([]Session, len(m.sessions))
	copy(out, m.sessions)
	return out
}

// AddSession appends a new session and persists it immediately.
func (m *chatSessionMgr) AddSession(conf Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Append via the standalone helper (which writes to JSONL)
	if err := AppendSession(conf); err != nil {
		return err
	}

	// Update in-memory cache
	m.sessions = append(m.sessions, conf)
	return nil
}

// RemoveSession removes a session by conversation ID.
func (m *chatSessionMgr) RemoveSession(conversationID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Filter out the session with matching ID
	var filtered []Session
	for _, s := range m.sessions {
		if s.ConversationID != conversationID {
			filtered = append(filtered, s)
		}
	}
	m.sessions = filtered

	// Re-persist the reduced set
	// For simplicity, rewrite the entire file (small N)
	if err := rewriteHistoryFile(m.sessions); err != nil {
		// Log but don't fail — the in-memory state is still valid
		fmt.Printf("[webhost] warning: failed to re-persist sessions: %v\n", err)
		return nil
	}

	return nil
}

// rewriteHistoryFile rewrites the JSONL history file from a slice of sessions.
func rewriteHistoryFile(sessions []Session) error {
	fpath := chatHistoryFile()
	dir := filepath.Dir(fpath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create chat history dir: %w", err)
	}

	f, err := os.Create(fpath)
	if err != nil {
		return fmt.Errorf("create chat history file: %w", err)
	}
	defer f.Close()

	w := bufio.NewWriter(f)
	for _, s := range sessions {
		b, _ := json.Marshal(s)
		w.Write(b)
		w.WriteByte('\n')
	}
	w.Flush()
	return nil
}
