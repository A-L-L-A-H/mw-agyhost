package security

import (
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func durableTestNonce(t *testing.T) string {
	t.Helper()
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}

func TestReplayStoreDurableAcquireOnceAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state", "replay.json")
	nonce := durableTestNonce(t)
	expires := time.Now().UTC().Add(time.Hour)

	first := NewReplayStore(ReplayStorePath(path))
	if err := first.CheckAndMark(nonce, expires); err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	if err := first.CheckAndMark(nonce, expires); err == nil {
		t.Fatal("same-process replay accepted")
	}

	restarted := NewReplayStore(ReplayStorePath(path))
	if err := restarted.CheckAndMark(nonce, expires); err == nil {
		t.Fatal("replay across restart accepted")
	}
}

func TestReplayStoreConcurrentAcquireExactlyOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "replay.json")
	nonce := durableTestNonce(t)
	expires := time.Now().UTC().Add(time.Hour)
	store := NewReplayStore(ReplayStorePath(path))

	const workers = 32
	start := make(chan struct{})
	results := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results <- store.CheckAndMark(nonce, expires)
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	successes := 0
	for err := range results {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("successes = %d, want 1", successes)
	}
}

func TestReplayStoreCorruptStateFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "replay.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"version":`), 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewReplayStore(ReplayStorePath(path))
	if err := store.CheckAndMark(durableTestNonce(t), time.Now().UTC().Add(time.Hour)); err == nil {
		t.Fatal("corrupt state accepted nonce")
	}
	if err := store.CheckAndMark(durableTestNonce(t), time.Now().UTC().Add(time.Hour)); err == nil {
		t.Fatal("failed store accepted nonce after first failure")
	}
}

func TestReplayStoreRejectsExpiredAndFutureEvidence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "replay.json")
	store := NewReplayStore(ReplayStorePath(path))
	now := time.Now().UTC()

	if err := store.CheckAndMark(durableTestNonce(t), now.Add(-time.Second)); err == nil {
		t.Fatal("expired evidence accepted")
	}
	if err := store.CheckAndMark(durableTestNonce(t), now.Add(2*MaxTokenLifetime)); err == nil {
		t.Fatal("future evidence accepted")
	}
	if store.Len() != 0 {
		t.Fatal("invalid evidence mutated replay state")
	}
}

func TestReplayStoreIOFailureDoesNotConsumeNonce(t *testing.T) {
	base := t.TempDir()
	blocking := filepath.Join(base, "blocked")
	if err := os.WriteFile(blocking, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(blocking, "replay.json")
	store := NewReplayStore(ReplayStorePath(path))
	nonce := durableTestNonce(t)
	if err := store.CheckAndMark(nonce, time.Now().UTC().Add(time.Hour)); err == nil {
		t.Fatal("durable write failure accepted nonce")
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("failed durable write left state file")
	}
	if store.Len() != 0 {
		t.Fatal("failed durable write mutated in-memory state")
	}
}

func TestReplayStoreLegacyMemoryModeStillWorks(t *testing.T) {
	store := NewReplayStore(time.Hour)
	nonce := durableTestNonce(t)
	if err := store.CheckAndMark(nonce, time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatalf("memory acquire: %v", err)
	}
	if err := store.CheckAndMark(nonce, time.Now().UTC().Add(time.Hour)); err == nil {
		t.Fatal("memory replay accepted")
	}
}

func TestVerifyUsesDurableReplayStore(t *testing.T) {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	tok, err := Issue("doctor", time.Hour, priv)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "replay.json")
	store := NewReplayStore(ReplayStorePath(path))
	if err := VerifyWithPinnedKey(tok, pub, store); err != nil {
		t.Fatalf("first verify: %v", err)
	}
	restarted := NewReplayStore(ReplayStorePath(path))
	if err := VerifyWithPinnedKey(tok, pub, restarted); err == nil {
		t.Fatal("token replay after restart accepted by Verify")
	}
}
