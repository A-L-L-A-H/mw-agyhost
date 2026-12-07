package webhost

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Session represents a chat model configuration and state.
type Session struct {
	ConversationID string `json:"conversation_id"`
	Model          string `json:"model"`
	Backend        string `json:"backend"` // magpie, ollama, lmstudio
	URL            string `json:"url"`
	Port           int    `json:"port"`
	QuietHours     bool   `json:"quiet_hours"`
	CreatedAt      string `json:"created_at"`
	LastAccessed   string `json:"last_accessed"`
}

var (
	historyMu sync.Mutex
)

func chatHistoryFile() string {
	home := os.Getenv("LOCALAPPDATA")
	if home == "" {
		home = os.Getenv("USERPROFILE")
	}
	if home == "" {
		home = "."
	}
	return filepath.Join(home, "AGY Host", "state", "chat-history.jsonl")
}

// AppendSession appends a new chat session entry to the JSONL history file.
// The entry is capped by removing oldest entries if count exceeds maxSessions.
func AppendSession(conf Session) error {
	fpath := chatHistoryFile()

	// Ensure directory exists
	dir := filepath.Dir(fpath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create chat history dir: %w", err)
	}

	historyMu.Lock()
	defer historyMu.Unlock()

	// Read existing entries
	var entries []Session
	f, err := os.Open(fpath)
	if err == nil {
		dec := json.NewDecoder(f)
		for {
			var s Session
			if err := dec.Decode(&s); err != nil {
				break
			}
			entries = append(entries, s)
		}
		f.Close()
	}

	// Set timestamp
	now := time.Now().Format(time.RFC3339)
	conf.CreatedAt = now
	conf.LastAccessed = now

	entries = append(entries, conf)

	// Cap at maxSessions (e.g., 50), drop oldest
	const maxSessions = 50
	if len(entries) > maxSessions {
		entries = entries[len(entries)-maxSessions:]
	}

	// Write back
	f, err = os.Create(fpath)
	if err != nil {
		return fmt.Errorf("create chat history file: %w", err)
	}
	defer f.Close()

	w := bufio.NewWriter(f)
	for _, e := range entries {
		// Redact secrets before writing
		e.Model = RedactSecretValues(e.Model)
		e.URL = RedactSecretValues(e.URL)

		b, _ := json.Marshal(e)
		w.Write(b)
		w.WriteByte('\n')
	}
	w.Flush()
	return nil
}

// LoadSessions reads all chat session entries from the JSONL history file.
func LoadSessions() []Session {
	fpath := chatHistoryFile()

	f, err := os.Open(fpath)
	if err != nil {
		return nil
	}
	defer f.Close()

	var entries []Session
	dec := json.NewDecoder(f)
	for {
		var s Session
		if err := dec.Decode(&s); err != nil {
			break
		}
		entries = append(entries, s)
	}
	return entries
}

// RedactSecretValues removes sensitive-looking keys from a string.
// Used before writing session data to disk.
func RedactSecretValues(data string) string {
	// Simple heuristic: replace values that look like tokens/keys
	// In production, use a proper secrets scanning library.
	replace := map[string]string{
		"token":     "[REDACTED]",
		"secret":    "[REDACTED]",
		"password":  "[REDACTED]",
		"api_key":   "[REDACTED]",
		"apikey":    "[REDACTED]",
		"accesskey": "[REDACTED]",
	}
	lower := strings.ToLower(data)
	for k, v := range replace {
		if strings.Contains(lower, k) {
			// Replace the value portion after the key
			data = strings.ReplaceAll(data, k, v)
		}
	}
	return data
}
