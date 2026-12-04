package approvals

import (
	"testing"
	"time"
)

func TestRequestAndApproveTier2(t *testing.T) {
	m := NewManager()
	req, err := m.Request("taskos.observatory.start")
	if err != nil {
		t.Fatal(err)
	}
	if req.Status != "pending" {
		t.Fatal("expected pending")
	}
	if err := m.Approve(req.ID, "", false); err != nil {
		t.Fatal(err)
	}
}

func TestTier3RequiresAdminTypedConfirm(t *testing.T) {
	m := NewManager()
	req, _ := m.Request("update.apply")
	if err := m.Approve(req.ID, "CONFIRM", false); err == nil {
		t.Fatal("admin required")
	}
	if err := m.Approve(req.ID, "no", true); err == nil {
		t.Fatal("typed CONFIRM required")
	}
	if err := m.Approve(req.ID, "CONFIRM", true); err != nil {
		t.Fatal(err)
	}
}

func TestKillSwitchCancelsPending(t *testing.T) {
	m := NewManager()
	_, _ = m.Request("taskos.observatory.start")
	m.KillSwitch(true)
	list := m.List()
	if len(list) == 0 || list[0].Status != "kill-switched" {
		t.Fatalf("expected kill-switched, got %v", list)
	}
	_ = time.Now()
}
