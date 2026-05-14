package apikey

import (
	"bytes"
	"strings"
	"testing"
)

func TestNewAndHash(t *testing.T) {
	full, prefix, hash, err := New()
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	if !strings.HasPrefix(full, Prefix) {
		t.Fatalf("expected prefix %s, got %s", Prefix, full)
	}
	if !strings.HasPrefix(prefix, Prefix) || len(prefix) != len(Prefix)+6 {
		t.Fatalf("bad display prefix: %s", prefix)
	}
	if len(hash) != 32 {
		t.Fatalf("hash must be 32 bytes")
	}
	if !bytes.Equal(hash, HashOf(full)) {
		t.Fatalf("HashOf must match generated hash")
	}
	other, _, _, _ := New()
	if other == full {
		t.Fatalf("two calls returned same key — randomness broken")
	}
}

func TestParseAuthorization(t *testing.T) {
	cases := []struct {
		name      string
		auth      string
		xApiKey   string
		want      string
		wantError bool
	}{
		{"bearer ok", "Bearer sk_live_abc", "", "sk_live_abc", false},
		{"x-api-key ok", "", "sk_live_xyz", "sk_live_xyz", false},
		{"missing", "", "", "", true},
		{"wrong prefix", "Bearer foo", "", "", true},
		{"no scheme", "sk_live_abc", "", "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ParseAuthorization(c.auth, c.xApiKey)
			if c.wantError {
				if err == nil {
					t.Fatalf("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != c.want {
				t.Fatalf("got %q want %q", got, c.want)
			}
		})
	}
}
