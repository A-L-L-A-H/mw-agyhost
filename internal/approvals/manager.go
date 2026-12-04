package approvals

import (
	"errors"
	"sync"
	"time"

	"github.com/A-L-L-A-H/mw-agyhost/internal/policy"
)

type Request struct {
	ID      string
	Action  string
	Tier    policy.Tier
	Created time.Time
	Expires time.Time
	Status  string
}

type Manager struct {
	mu       sync.Mutex
	requests map[string]*Request
}

func NewManager() *Manager {
	return &Manager{requests: map[string]*Request{}}
}

func (m *Manager) Request(action string) (*Request, error) {
	a, err := policy.Lookup(action)
	if err != nil {
		return nil, err
	}
	if a.Tier < policy.Tier2ExplicitConfirm {
		return &Request{Action: action, Tier: a.Tier, Status: "auto-approved"}, nil
	}
	req := &Request{
		ID:      action + "-" + time.Now().UTC().Format("20060102150405.000000000"),
		Action:  action,
		Tier:    a.Tier,
		Created: time.Now().UTC(),
		Expires: time.Now().UTC().Add(5 * time.Minute),
		Status:  "pending",
	}
	m.mu.Lock()
	m.requests[req.ID] = req
	m.mu.Unlock()
	return req, nil
}

func (m *Manager) Approve(id, typedConfirm string, admin bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	req, ok := m.requests[id]
	if !ok {
		return errors.New("unknown request")
	}
	if req.Status != "pending" {
		return errors.New("already resolved")
	}
	if time.Now().UTC().After(req.Expires) {
		req.Status = "expired"
		return errors.New("request expired")
	}
	a, err := policy.Lookup(req.Action)
	if err != nil {
		return err
	}
	ap := policy.Approval{Approved: true, Admin: admin, TypedConfirm: typedConfirm, At: time.Now().UTC()}
	if err := policy.Evaluate(a, ap, false); err != nil {
		return err
	}
	req.Status = "approved"
	return nil
}

func (m *Manager) Deny(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	req, ok := m.requests[id]
	if !ok {
		return errors.New("unknown request")
	}
	req.Status = "denied"
	return nil
}

func (m *Manager) KillSwitch(active bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, req := range m.requests {
		if active && req.Status == "pending" {
			req.Status = "kill-switched"
		}
	}
}

func (m *Manager) List() []Request {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Request, 0, len(m.requests))
	for _, r := range m.requests {
		out = append(out, *r)
	}
	return out
}
