package metadata

import (
	"bytes"
	"strings"
	"testing"
)

func TestKeyHintRevealsOnlyTheEnds(t *testing.T) {
	for in, want := range map[string]string{
		"abcdefghijklmnopqrstuvwxyz": "abcd...wxyz",
		"abcdefghijklmnop":           "abcd...mnop",
		"abcdefghijklmno":            "...lmno",
		"abcdefgh":                   "...efgh",
		"abcdefg":                    "",
		"":                           "",
	} {
		if got := KeyHint(in); got != want {
			t.Errorf("KeyHint(%q) = %q, want %q", in, got, want)
		}
		if h := KeyHint(in); len(in) > 0 && h != "" && strings.Contains(h, in) {
			t.Errorf("hint %q contains the whole key", h)
		}
	}
}

func TestNormalizeProviderKey(t *testing.T) {
	if k, err := NormalizeProviderKey(ProviderHardcover, "  Bearer eyJabc.def  "); err != nil || k != "eyJabc.def" {
		t.Fatalf("hardcover bearer prefix: %q %v", k, err)
	}
	if k, err := NormalizeProviderKey(ProviderGoogleBooks, " AIzaKey "); err != nil || k != "AIzaKey" {
		t.Fatalf("trim: %q %v", k, err)
	}
	for _, bad := range []string{"", "   ", "two\nlines", "tab\there", strings.Repeat("x", maxProviderKeyBytes+1)} {
		if _, err := NormalizeProviderKey(ProviderGoogleBooks, bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestProviderKeyCiphertextIsBoundToProviderAndSecret(t *testing.T) {
	secret := bytes.Repeat([]byte{7}, 32)
	s, err := NewKeyStore(nil, secret)
	if err != nil {
		t.Fatal(err)
	}
	nonce, ct, err := s.seal(ProviderHardcover, "token-value-123456")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(ct, []byte("token-value")) {
		t.Fatal("ciphertext contains the key")
	}
	if got, err := s.open(ProviderHardcover, nonce, ct); err != nil || got != "token-value-123456" {
		t.Fatalf("open: %q %v", got, err)
	}
	if _, err := s.open(ProviderGoogleBooks, nonce, ct); err == nil {
		t.Fatal("ciphertext opened as another provider's key")
	}
	other, _ := NewKeyStore(nil, bytes.Repeat([]byte{8}, 32))
	if _, err := other.open(ProviderHardcover, nonce, ct); err == nil {
		t.Fatal("ciphertext opened with a different server secret")
	}
	if _, err := NewKeyStore(nil, []byte("short")); err == nil {
		t.Fatal("accepted a short server secret")
	}
}

func TestProvidersReadKeysLive(t *testing.T) {
	keys := &Keys{}
	providers := NewProvidersWithKeys("", keys)
	hc, ok := providers[ProviderHardcover].(Hardcover)
	if !ok {
		t.Fatal("Hardcover is not registered")
	}
	if Configured(hc) {
		t.Fatal("Hardcover reports configured without a token")
	}
	m := map[string]string{ProviderHardcover: "tok", ProviderGoodreads: "gr-key", ProviderGoogleBooks: "gb-key"}
	keys.v.Store(&m)
	if !Configured(hc) || hc.authorization() != "Bearer tok" {
		t.Fatalf("Hardcover after saving a token: configured=%v auth=%q", Configured(hc), hc.authorization())
	}
	if g := providers[ProviderGoodreads].(Goodreads); g.apiKey() != "gr-key" {
		t.Fatalf("Goodreads key %q", g.apiKey())
	}
	empty := map[string]string{}
	keys.v.Store(&empty)
	if Configured(hc) {
		t.Fatal("Hardcover still configured after its token was cleared")
	}
	if g := providers[ProviderGoodreads].(Goodreads); g.apiKey() != goodreadsPublicKey {
		t.Fatal("Goodreads does not fall back to the built-in key")
	}
	if Configured(nil) {
		t.Fatal("a missing provider reports configured")
	}
	if !Configured(providers[ProviderOpenLibrary]) {
		t.Fatal("a keyless provider reports unconfigured")
	}
}
