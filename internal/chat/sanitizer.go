package chat

import (
	"encoding/json"
	"errors"
	"strings"
)

const (
	UntrustedStart = "<<<UNTRUSTED_MODEL_OUTPUT_START>>>"
	UntrustedEnd   = "<<<UNTRUSTED_MODEL_OUTPUT_END>>>"
)

type CapabilityProposal struct {
	Capability string         `json:"capability"`
	Args       map[string]any `json:"args,omitempty"`
	Reason     string         `json:"reason,omitempty"`
}

var allowedReadOnlyTools = map[string]bool{
	"host.status":     true,
	"discovery.list":  true,
	"taskos.snapshot": true,
	"report.latest":   true,
	"doctor.check":    true,
}

func WrapUntrusted(content string) string {
	return UntrustedStart + "\n" + content + "\n" + UntrustedEnd
}

func ParseProposal(raw string) (*CapabilityProposal, error) {
	trimmed := strings.TrimSpace(raw)
	start := strings.Index(trimmed, "{")
	end := strings.LastIndex(trimmed, "}")
	if start == -1 || end == -1 || end <= start {
		return nil, errors.New("no JSON proposal found")
	}
	var p CapabilityProposal
	if err := json.Unmarshal([]byte(trimmed[start:end+1]), &p); err != nil {
		return nil, err
	}
	if p.Capability == "" {
		return nil, errors.New("empty capability")
	}
	return &p, nil
}

func IsReadOnlyAllowed(capability string) bool {
	return allowedReadOnlyTools[capability]
}

func RejectShellProposals(p *CapabilityProposal) error {
	if p == nil {
		return nil
	}
	lower := strings.ToLower(p.Capability)
	for _, banned := range []string{"exec", "shell", "cmd", "powershell", "bash", "delete", "rm", "format"} {
		if strings.Contains(lower, banned) {
			return errors.New("shell or destructive capability rejected")
		}
	}
	return nil
}
