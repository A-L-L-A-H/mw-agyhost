package webhost

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/A-L-L-A-H/mw-agyhost/internal/security"
)

type mockDaemon struct {
	active bool
	fail   bool
}

func (m *mockDaemon) SetKillSwitch(active bool) error {
	if m.fail {
		return io.ErrClosedPipe
	}
	m.active = active
	return nil
}

func (m *mockDaemon) KillSwitch() bool {
	return m.active
}

func pinTestKey(t *testing.T, pub ed25519.PublicKey) {
	t.Helper()

	oldPinned := append(ed25519.PublicKey(nil), security.PinnedEd25519PublicKey...)
	oldPinnedAlias := append(ed25519.PublicKey(nil), security.PinnedPublicKey...)
	oldEmbedded := append(ed25519.PublicKey(nil), security.EmbeddedPinnedPublicKey...)
	oldApprovedEd := security.ApprovedEd25519PublicKeys
	oldPinnedEd := security.PinnedEd25519PublicKeys
	oldApproved := security.ApprovedPublicKeys
	oldPinnedPublics := security.PinnedPublicKeys
	oldTrusted := security.TrustedEd25519PublicKeys

	pinned := append(ed25519.PublicKey(nil), pub...)
	security.PinnedEd25519PublicKey = pinned
	security.PinnedPublicKey = append(ed25519.PublicKey(nil), pinned...)
	security.EmbeddedPinnedPublicKey = append(ed25519.PublicKey(nil), pinned...)
	security.ApprovedEd25519PublicKeys = []ed25519.PublicKey{append(ed25519.PublicKey(nil), pinned...)}
	security.PinnedEd25519PublicKeys = []ed25519.PublicKey{append(ed25519.PublicKey(nil), pinned...)}
	security.ApprovedPublicKeys = []ed25519.PublicKey{append(ed25519.PublicKey(nil), pinned...)}
	security.PinnedPublicKeys = []ed25519.PublicKey{append(ed25519.PublicKey(nil), pinned...)}
	security.TrustedEd25519PublicKeys = []ed25519.PublicKey{append(ed25519.PublicKey(nil), pinned...)}

	t.Cleanup(func() {
		security.PinnedEd25519PublicKey = oldPinned
		security.PinnedPublicKey = oldPinnedAlias
		security.EmbeddedPinnedPublicKey = oldEmbedded
		security.ApprovedEd25519PublicKeys = oldApprovedEd
		security.PinnedEd25519PublicKeys = oldPinnedEd
		security.ApprovedPublicKeys = oldApproved
		security.PinnedPublicKeys = oldPinnedPublics
		security.TrustedEd25519PublicKeys = oldTrusted
	})
}

func issueValidEvidence(t *testing.T, pub ed25519.PublicKey, priv ed25519.PrivateKey, planHash, nonce string, timestamp time.Time) *killSwitchApprovalEvidence {
	return issueValidEvidenceForActive(t, pub, priv, planHash, nonce, timestamp, true)
}

func issueValidEvidenceForActive(t *testing.T, pub ed25519.PublicKey, priv ed25519.PrivateKey, planHash, nonce string, timestamp time.Time, active bool) *killSwitchApprovalEvidence {
	approvedAt, err := time.Parse(time.RFC3339Nano, timestamp.UTC().Format(time.RFC3339Nano))
	if err != nil {
		t.Fatal(err)
	}
	msg, err := json.Marshal(struct {
		PlanHash   string    `json:"plan_hash"`
		Capability string    `json:"capability"`
		Active     bool      `json:"active"`
		ApprovedBy string    `json:"approved_by"`
		ApprovedAt time.Time `json:"approved_at"`
		Nonce      string    `json:"nonce"`
		Timestamp  time.Time `json:"timestamp"`
	}{PlanHash: planHash, Capability: "kill-switch", Active: active, ApprovedBy: "operator", ApprovedAt: approvedAt, Nonce: nonce, Timestamp: timestamp})
	if err != nil {
		t.Fatal(err)
	}
	sig := ed25519.Sign(priv, msg)
	approved := true
	confirmed := true
	planValid := true
	sigValid := true
	nowStr := approvedAt.Format(time.RFC3339Nano)
	return &killSwitchApprovalEvidence{
		Approved:       &approved,
		Confirmed:      &confirmed,
		PlanValid:      &planValid,
		SignatureValid: &sigValid,
		PlanHash:       planHash,
		Signature:      base64.RawURLEncoding.EncodeToString(sig),
		PublicKey:      base64.RawURLEncoding.EncodeToString(pub),
		ApprovedBy:     "operator",
		ApprovedAt:     nowStr,
		Nonce:          nonce,
		Timestamp:      timestamp.Format(time.RFC3339Nano),
	}
}

func TestHostCheckAndCookie(t *testing.T) {
	s := New(nil, nil, nil, nil, "")
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	base := s.Addr()

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	// 1. Evil Host should be rejected with 403
	req, _ := http.NewRequest(http.MethodGet, base+"/", nil)
	req.Host = "evil.example"
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for evil host, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 1b. A loopback host using any port other than this Server's port is rejected.
	_, listenerPort, err := netSplitHostPortForTest(base)
	if err != nil {
		t.Fatal(err)
	}
	wrongPort := "1"
	if listenerPort == wrongPort {
		wrongPort = "2"
	}
	req, _ = http.NewRequest(http.MethodGet, base+"/", nil)
	req.Host = "127.0.0.1:" + wrongPort
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for wrong loopback port %s, got %d", wrongPort, resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 2. Loopback hosts (127.0.0.1 and localhost) with listener port should succeed and set agy-host cookie
	_, listenerPort, err = netSplitHostPortForTest(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, hostStr := range []string{"127.0.0.1", "localhost"} {
		targetURL := "http://" + hostStr + ":" + listenerPort
		resp, err = client.Get(targetURL + "/chat")
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK || len(resp.Cookies()) == 0 {
			t.Fatalf("expected 200 and cookie for host %s, got %d (cookies: %d)", hostStr, resp.StatusCode, len(resp.Cookies()))
		}
		cookie := resp.Cookies()[0]
		if cookie.Name != "agy-host" {
			t.Fatalf("expected cookie name agy-host, got %s", cookie.Name)
		}
		_ = resp.Body.Close()

		// Authorized API call
		req, _ = http.NewRequest(http.MethodGet, targetURL+"/api/status", nil)
		req.AddCookie(cookie)
		resp, err = client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 for authorized API on host %s, got %d", hostStr, resp.StatusCode)
		}
		_ = resp.Body.Close()
	}

	// 3. Missing cookie for authenticated API returns 401
	resp, err = client.Get(base + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for missing cookie, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()
}

func netSplitHostPortForTest(addr string) (string, string, error) {
	u, err := url.Parse(addr)
	if err != nil {
		return "", "", err
	}
	return net.SplitHostPort(u.Host)
}

func TestKillSwitchRoutingAndValidation(t *testing.T) {
	pub, priv, err := security.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	pinTestKey(t, pub)

	daemon := &mockDaemon{active: false}
	s := New(nil, nil, nil, nil, "", daemon)
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	base := s.Addr()

	client := &http.Client{}

	// Obtain cookie via GET /settings
	reqGet, _ := http.NewRequest(http.MethodGet, base+"/settings", nil)
	reqGet.Header.Set("Origin", base)
	resp, err := client.Do(reqGet)
	if err != nil {
		t.Fatal(err)
	}
	cookie := resp.Cookies()[0]
	_ = resp.Body.Close()

	// A. GET on kill-switch endpoint (not POST) should be rejected (405)
	req, _ := http.NewRequest(http.MethodGet, base+"/api/settings/kill-switch", nil)
	req.AddCookie(cookie)
	req.Header.Set("Origin", base)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for GET kill-switch, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()

	// B. POST with missing approval evidence should return 403
	bodyJSON := `{"active":true}`
	req, _ = http.NewRequest(http.MethodPost, base+"/api/settings/kill-switch", strings.NewReader(bodyJSON))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", base)
	req.AddCookie(cookie)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for missing approval evidence, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()
	if daemon.KillSwitch() {
		t.Fatal("kill switch should remain false when evidence is missing")
	}

	// B2. Boolean-only evidence without an authentic signature must be rejected.
	booleanOnly := `{"active":true,"approval_evidence":{"approved":true,"confirmed":true,"plan_valid":true,"signature_valid":true}}`
	req, _ = http.NewRequest(http.MethodPost, base+"/api/settings/kill-switch", strings.NewReader(booleanOnly))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", base)
	req.AddCookie(cookie)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for boolean-only approval, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()

	// B3. Same-origin mutation must not accept a missing or mismatched Origin.
	for _, tc := range []struct {
		name   string
		origin string
	}{
		{name: "missing-origin", origin: ""},
		{name: "wrong-port", origin: "http://127.0.0.1:1"},
		{name: "wrong-scheme", origin: strings.Replace(base, "http://", "https://", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			evidence := issueValidEvidence(t, pub, priv, "origin-test", "origin-nonce-"+tc.name, time.Now().UTC())
			payload, err := json.Marshal(killSwitchRequest{Active: boolPtr(true), ApprovalEvidence: evidence})
			if err != nil {
				t.Fatal(err)
			}
			badReq, err := http.NewRequest(http.MethodPost, base+"/api/settings/kill-switch", bytes.NewReader(payload))
			if err != nil {
				t.Fatal(err)
			}
			badReq.Header.Set("Content-Type", "application/json")
			if tc.origin != "" {
				badReq.Header.Set("Origin", tc.origin)
			}
			badReq.AddCookie(cookie)
			badResp, err := client.Do(badReq)
			if err != nil {
				t.Fatal(err)
			}
			if badResp.StatusCode != http.StatusForbidden {
				t.Fatalf("expected 403 for %s, got %d", tc.name, badResp.StatusCode)
			}
			_ = badResp.Body.Close()
		})
	}

	// B4. A validly encoded but tampered signature and an unpinned key fail.
	tampered := issueValidEvidence(t, pub, priv, "signature-test", "signature-nonce-123456", time.Now().UTC())
	signatureBytes, err := base64.RawURLEncoding.DecodeString(tampered.Signature)
	if err != nil {
		t.Fatal(err)
	}
	signatureBytes[0] ^= 0x01
	tampered.Signature = base64.RawURLEncoding.EncodeToString(signatureBytes)

	unpinnedPub, unpinnedPriv, err := security.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	unpinned := issueValidEvidence(t, unpinnedPub, unpinnedPriv, "unpinned-test", "unpinned-nonce-123456", time.Now().UTC())
	for _, tc := range []struct {
		name string
		ev   *killSwitchApprovalEvidence
	}{
		{name: "tampered-signature", ev: tampered},
		{name: "unpinned-key", ev: unpinned},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload, err := json.Marshal(killSwitchRequest{Active: boolPtr(true), ApprovalEvidence: tc.ev})
			if err != nil {
				t.Fatal(err)
			}
			badReq, err := http.NewRequest(http.MethodPost, base+"/api/settings/kill-switch", bytes.NewReader(payload))
			if err != nil {
				t.Fatal(err)
			}
			badReq.Header.Set("Content-Type", "application/json")
			badReq.Header.Set("Origin", base)
			badReq.AddCookie(cookie)
			badResp, err := client.Do(badReq)
			if err != nil {
				t.Fatal(err)
			}
			if badResp.StatusCode != http.StatusForbidden {
				t.Fatalf("expected 403 for %s, got %d", tc.name, badResp.StatusCode)
			}
			_ = badResp.Body.Close()
		})
	}

	// B5. Nested duplicate JSON keys must be rejected.
	nestedDuplicate := `{"active":true,"approval_evidence":{"approved":true,"approved":false,"plan_valid":true}}`
	dupReq, err := http.NewRequest(http.MethodPost, base+"/api/settings/kill-switch", strings.NewReader(nestedDuplicate))
	if err != nil {
		t.Fatal(err)
	}
	dupReq.Header.Set("Content-Type", "application/json")
	dupReq.Header.Set("Origin", base)
	dupReq.AddCookie(cookie)
	dupResp, err := client.Do(dupReq)
	if err != nil {
		t.Fatal(err)
	}
	if dupResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for nested duplicate JSON, got %d", dupResp.StatusCode)
	}
	_ = dupResp.Body.Close()

	// C. POST with valid signed approval evidence should succeed
	nonce := "test-nonce-12345678"
	now := time.Now().UTC()
	ev := issueValidEvidence(t, pub, priv, "plan-hash-1", nonce, now)
	reqData := killSwitchRequest{
		Active:           boolPtr(true),
		ApprovalEvidence: ev,
	}
	bData, _ := json.Marshal(reqData)

	req, _ = http.NewRequest(http.MethodPost, base+"/api/settings/kill-switch", bytes.NewReader(bData))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", base)
	req.AddCookie(cookie)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200 for valid kill switch mutation, got %d: %s", resp.StatusCode, string(bodyBytes))
	}
	_ = resp.Body.Close()
	if !daemon.KillSwitch() {
		t.Fatal("daemon kill switch should be active")
	}

	// C2. Replay of nonce should be rejected (403)
	req, _ = http.NewRequest(http.MethodPost, base+"/api/settings/kill-switch", bytes.NewReader(bData))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", base)
	req.AddCookie(cookie)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for replayed nonce, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()

	// D. Injected daemon failure should return 500 and not change daemon state
	daemon.fail = true
	nonce2 := "test-nonce-87654321"
	ev2 := issueValidEvidenceForActive(t, pub, priv, "plan-hash-2", nonce2, time.Now().UTC(), false)
	reqData2 := killSwitchRequest{
		Active:           boolPtr(false),
		ApprovalEvidence: ev2,
	}
	bData2, _ := json.Marshal(reqData2)

	req, _ = http.NewRequest(http.MethodPost, base+"/api/settings/kill-switch", bytes.NewReader(bData2))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", base)
	req.AddCookie(cookie)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("expected 500 when daemon persistence fails, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()
	if !daemon.KillSwitch() {
		t.Fatal("daemon kill switch state must not change on persistence failure")
	}
	daemon.fail = false

	// D2. Failed persistence does not burn the approval nonce; retry may complete.
	req, _ = http.NewRequest(http.MethodPost, base+"/api/settings/kill-switch", bytes.NewReader(bData2))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", base)
	req.AddCookie(cookie)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected retry after persistence failure to succeed, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()
	if daemon.KillSwitch() {
		t.Fatal("retry should persist the requested inactive state")
	}

	// E. Fallback constructor (5 arguments, no daemon) returns 503 service unavailable
	sFallback := New(nil, nil, nil, nil, "")
	if err := sFallback.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer sFallback.Stop()
	respFallback, err := client.Get(sFallback.Addr() + "/settings")
	if err != nil {
		t.Fatal(err)
	}
	cookieFallback := respFallback.Cookies()[0]
	_ = respFallback.Body.Close()

	reqFallback, _ := http.NewRequest(http.MethodPost, sFallback.Addr()+"/api/settings/kill-switch", bytes.NewReader(bData))
	reqFallback.Header.Set("Content-Type", "application/json")
	reqFallback.Header.Set("Origin", sFallback.Addr())
	reqFallback.AddCookie(cookieFallback)
	respFallback, err = client.Do(reqFallback)
	if err != nil {
		t.Fatal(err)
	}
	if respFallback.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for fallback server without daemon, got %d", respFallback.StatusCode)
	}
	_ = respFallback.Body.Close()
}

func boolPtr(v bool) *bool {
	return &v
}
