package crypto

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func TestPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("hunter2!")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if !VerifyPassword(hash, "hunter2!") {
		t.Fatalf("expected verify ok")
	}
	if VerifyPassword(hash, "wrong") {
		t.Fatalf("expected verify fail for wrong password")
	}
}

func TestRandomTokenAndSHA(t *testing.T) {
	tok, err := RandomToken(24)
	if err != nil {
		t.Fatalf("random: %v", err)
	}
	if strings.Contains(tok, "=") {
		t.Fatalf("token should be raw url base64 without padding: %q", tok)
	}
	h := SHA256String(tok)
	if len(h) != 32 {
		t.Fatalf("sha256 must be 32 bytes, got %d", len(h))
	}
}

func TestAESGCMRoundTrip(t *testing.T) {
	keyBytes := make([]byte, 32)
	for i := range keyBytes {
		keyBytes[i] = byte(i)
	}
	keyB64 := base64.StdEncoding.EncodeToString(keyBytes)

	key, err := LoadMasterKey(keyB64)
	if err != nil {
		t.Fatalf("load key: %v", err)
	}
	plain := []byte("provider api key sk-abcdef")
	ct, err := Encrypt(key, plain)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if bytes.Contains(ct, plain) {
		t.Fatalf("plaintext leaked into ciphertext")
	}
	pt, err := Decrypt(key, ct)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if !bytes.Equal(pt, plain) {
		t.Fatalf("roundtrip mismatch: %s", pt)
	}
}

func TestLoadMasterKeyRejectsBadSize(t *testing.T) {
	_, err := LoadMasterKey(base64.StdEncoding.EncodeToString([]byte("short")))
	if err == nil {
		t.Fatalf("expected error on bad size")
	}
}
