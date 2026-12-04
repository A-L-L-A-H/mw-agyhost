package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type AuditEvent struct {
	TS     string         `json:"ts"`
	Action string         `json:"action"`
	Actor  string         `json:"actor"`
	Meta   map[string]any `json:"meta,omitempty"`
	Prev   string         `json:"prev"`
	Hash   string         `json:"hash"`
}

type AuditLog struct{ Path string }

func NewAuditLog(dir string) (*AuditLog, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &AuditLog{Path: filepath.Join(dir, "audit.jsonl")}, nil
}

func (a *AuditLog) Append(action, actor string, meta map[string]any) error {
	prev, err := a.lastHash()
	if err != nil {
		return err
	}
	e := AuditEvent{
		TS:     time.Now().UTC().Format(time.RFC3339Nano),
		Action: action,
		Actor:  actor,
		Meta:   meta,
		Prev:   prev,
	}
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(b)
	e.Hash = hex.EncodeToString(sum[:])
	b, err = json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(a.Path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	return err
}

func (a *AuditLog) lastHash() (string, error) {
	b, err := os.ReadFile(a.Path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	lines := splitLines(string(b))
	if len(lines) == 0 {
		return "", nil
	}
	var e AuditEvent
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &e); err != nil {
		return "", err
	}
	return e.Hash, nil
}

func splitLines(s string) []string {
	res := make([]string, 0, 8)
	cur := ""
	for _, r := range s {
		if r == '\n' {
			if cur != "" {
				res = append(res, cur)
			}
			cur = ""
			continue
		}
		cur += string(r)
	}
	if cur != "" {
		res = append(res, cur)
	}
	return res
}
