package webhost

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestHostCheckAndCookie(t *testing.T) {
	s := New(nil, nil, nil, nil, "")
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	base := s.Addr()

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequest(http.MethodGet, base+"/", nil)
	req.Host = "evil.example"
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("host check failed: %d", resp.StatusCode)
	}
	_ = resp.Body.Close()

	resp, err = client.Get(base + "/chat")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || len(resp.Cookies()) == 0 {
		t.Fatalf("cookie not set: %d cookies=%d", resp.StatusCode, len(resp.Cookies()))
	}
	cookie := resp.Cookies()[0]
	_ = resp.Body.Close()

	req, _ = http.NewRequest(http.MethodGet, base+"/api/status", nil)
	req.AddCookie(cookie)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authorized API failed: %d", resp.StatusCode)
	}
	b, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(b), "local-first-read-only") {
		t.Fatalf("unexpected body %s", b)
	}
	_ = resp.Body.Close()

	resp, err = client.Get(base + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthorized API should fail: %d", resp.StatusCode)
	}
	_ = resp.Body.Close()
}

func TestCapabilitiesEndpoint(t *testing.T) {
	s := New(nil, nil, nil, nil, "")
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	client := &http.Client{}
	resp, err := client.Get(s.Addr() + "/chat")
	if err != nil {
		t.Fatal(err)
	}
	cookie := resp.Cookies()[0]
	_ = resp.Body.Close()
	req, _ := http.NewRequest(http.MethodGet, s.Addr()+"/.well-known/agy-capabilities", nil)
	req.AddCookie(cookie)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("capabilities failed: %d", resp.StatusCode)
	}
	_ = resp.Body.Close()
}
