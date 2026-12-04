package security

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"
)

func TestPrintGeneratedPin(t *testing.T) {
	pub, _, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	for i, b := range pub {
		if i%8 == 0 {
			if i != 0 {
				t.Log(" ")
			}
		}
		_ = b
	}
	t.Logf("%x", []byte(pub))
	t.Log(base64.RawURLEncoding.EncodeToString(pub))
}

func TestCapabilityTokenRoundTrip(t *testing.T) {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	tok, err := Issue("discovery.list", 5*time.Minute, priv)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyWithPinnedKey(tok, pub); err != nil {
		t.Fatal(err)
	}
	s, err := EncodeToken(tok)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeToken(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyWithPinnedKey(decoded, pub); err != nil {
		t.Fatal(err)
	}
}

func TestCapabilityTokenTamper(t *testing.T) {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	tok, err := Issue("doctor", 5*time.Minute, priv)
	if err != nil {
		t.Fatal(err)
	}
	copied := *tok
	tok = &copied
	tok.Capability = "shell.exec"
	if err := VerifyWithPinnedKey(tok, pub); err == nil {
		t.Fatal("tampered token should fail")
	}
}

func TestCapabilityTokenRejectsMalformedFields(t *testing.T) {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	valid, err := Issue("doctor", 5*time.Minute, priv)
	if err != nil {
		t.Fatal(err)
	}

	for _, raw := range [][]byte{
		nil,
		[]byte(`{}`),
		[]byte(`{"pub":"!","sig":"!","exp":"bad"}`),
		[]byte(`{"pub":"a","sig":"b","exp":"9999-12-31T23:59:59Z"}`),
	} {
		var tok CapabilityToken
		if len(raw) == 0 {
			continue
		}
		if json.Unmarshal(raw, &tok) == nil {
			if err := VerifyWithPinnedKey(&tok, pub); err == nil {
				t.Fatalf("malformed token unexpectedly verified: %q", raw)
			}
		}
	}

	for _, capability := range []string{"host.status", "shell.exec", "wildcard.delete", "free-form shell"} {
		if _, err := Issue(capability, 5*time.Minute, priv); err == nil {
			t.Fatalf("forbidden or unallowlisted capability accepted: %q", capability)
		}
	}

	future := *valid
	future.IssuedAt = time.Now().UTC().Add(time.Hour)
	future.Signature = ""
	futureUnsigned, err := unsignedTokenBytes(&future)
	if err != nil {
		t.Fatal(err)
	}
	future.Signature = base64.RawURLEncoding.EncodeToString(signBytes(priv, futureUnsigned))
	if err := VerifyWithPinnedKey(&future, pub); err == nil {
		t.Fatal("future-issued token unexpectedly verified")
	}

	expired := *valid
	expired.IssuedAt = time.Now().UTC().Add(-2 * time.Hour)
	expired.ExpiresAt = time.Now().UTC().Add(-time.Hour)
	expiredUnsigned, err := unsignedTokenBytes(&expired)
	if err != nil {
		t.Fatal(err)
	}
	expired.Signature = base64.RawURLEncoding.EncodeToString(signBytes(priv, expiredUnsigned))
	if err := VerifyWithPinnedKey(&expired, pub); err == nil {
		t.Fatal("expired token unexpectedly verified")
	}
}

func signBytes(priv ed25519.PrivateKey, msg []byte) []byte {
	return ed25519.Sign(priv, msg)
}

func FuzzCapabilityTokenVerify(f *testing.F) {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		f.Fatal(err)
	}
	valid, err := Issue("doctor", 24*time.Hour, priv)
	if err != nil {
		f.Fatal(err)
	}
	validJSON, err := json.Marshal(valid)
	if err != nil {
		f.Fatal(err)
	}

	f.Add(validJSON)
	f.Add([]byte(`{}`))
	f.Add([]byte(`null`))
	f.Add([]byte(`{"pub":"!","sig":"!","exp":"bad"}`))
	f.Add([]byte(`[]`))

	f.Fuzz(func(t *testing.T, raw []byte) {
		var tok CapabilityToken
		if err := json.Unmarshal(raw, &tok); err == nil {
			_ = VerifyWithPinnedKey(&tok, pub)
		}
	})
}
