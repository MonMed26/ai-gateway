package paymenku

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"testing"
	"time"
)

func TestVerifySignatureOK(t *testing.T) {
	secret := "topsecret"
	body := []byte(`{"event":"payment.status_updated","trx_id":"IDP123","status":"paid"}`)
	ts := strconv.FormatInt(time.Now().Unix(), 10)

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	sig := hex.EncodeToString(mac.Sum(nil))

	if err := VerifySignature(secret, ts, body, sig, 5*time.Minute); err != nil {
		t.Fatalf("expected ok, got %v", err)
	}
}

func TestVerifySignatureBad(t *testing.T) {
	body := []byte(`hello`)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	if err := VerifySignature("secret", ts, body, "deadbeef", 5*time.Minute); err == nil {
		t.Fatalf("expected mismatch error")
	}
}

func TestVerifySignatureDrift(t *testing.T) {
	old := strconv.FormatInt(time.Now().Add(-10*time.Minute).Unix(), 10)
	if err := VerifySignature("s", old, []byte("x"), "00", 5*time.Minute); err == nil {
		t.Fatalf("expected drift error")
	}
}
