package metadata

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/jackc/pgx/v5/pgxpool"
)

// KeyedProviders are the sources whose key an administrator enters in Litara (ADR-0132), in display order.
var KeyedProviders = []string{ProviderHardcover, ProviderGoogleBooks, ProviderGoodreads}

const maxProviderKeyBytes = 4096

// Keys is the live set of provider keys. Providers read it on every request, so a saved or cleared key takes effect
// without a restart. A nil *Keys has no keys.
type Keys struct {
	v atomic.Pointer[map[string]string]
}

// Get returns the stored key for provider, or "".
func (k *Keys) Get(provider string) string {
	if k == nil {
		return ""
	}
	if m := k.v.Load(); m != nil {
		return (*m)[provider]
	}
	return ""
}

// StaticKeys returns a Keys holding fixed values, for tests and tools.
func StaticKeys(values map[string]string) *Keys {
	k := &Keys{}
	m := make(map[string]string, len(values))
	for p, v := range values {
		m[p] = v
	}
	k.v.Store(&m)
	return k
}

// Configured reports whether a provider that needs credentials has them. Providers without the method are always
// usable.
func Configured(p any) bool {
	if c, ok := p.(interface{ Configured() bool }); ok {
		return c.Configured()
	}
	return p != nil
}

// KeyState describes one stored key without revealing it.
type KeyState struct {
	Provider string
	// State is unset, set, or unreadable (stored under a different LITARA_SECRET_KEY or damaged).
	State     string
	Hint      string
	UpdatedAt *time.Time
}

// KeyStore keeps provider keys encrypted in the database and loads them into Keys (ADR-0132).
type KeyStore struct {
	pool *pgxpool.Pool
	aead cipher.AEAD
	Keys *Keys

	mu         sync.Mutex // serializes writes so the in-memory map follows the database
	unreadable map[string]bool
}

// NewKeyStore derives the encryption key from the server secret. Nothing is read until Load.
func NewKeyStore(pool *pgxpool.Pool, serverSecret []byte) (*KeyStore, error) {
	if len(serverSecret) != 32 {
		return nil, errors.New("provider keys need a 32-byte server secret")
	}
	aead, err := keyAEAD(serverSecret)
	if err != nil {
		return nil, err
	}
	return &KeyStore{pool: pool, aead: aead, Keys: &Keys{}, unreadable: map[string]bool{}}, nil
}

func keyAEAD(serverSecret []byte) (cipher.AEAD, error) {
	mac := hmac.New(sha256.New, serverSecret)
	mac.Write([]byte("litara-provider-keys-v1"))
	block, err := aes.NewCipher(mac.Sum(nil))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func keyAAD(provider string) []byte { return []byte("litara-provider-key-v1|" + provider) }

func (s *KeyStore) seal(provider, key string) (nonce, ct []byte, err error) {
	nonce = make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, err
	}
	return nonce, s.aead.Seal(nil, nonce, []byte(key), keyAAD(provider)), nil
}

func (s *KeyStore) open(provider string, nonce, ct []byte) (string, error) {
	if len(nonce) != s.aead.NonceSize() {
		return "", errors.New("invalid nonce")
	}
	b, err := s.aead.Open(nil, nonce, ct, keyAAD(provider))
	return string(b), err
}

// Load reads every stored key. A key that cannot be decrypted is treated as not set and reported as unreadable; it is
// never deleted. It returns the providers whose keys were unreadable.
func (s *KeyStore) Load(ctx context.Context) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, bad, err := s.reload(ctx)
	return bad, err
}

func (s *KeyStore) reload(ctx context.Context) ([]sqlcgen.ProviderKey, []string, error) {
	rows, err := sqlcgen.New(s.pool).ListProviderKeys(ctx)
	if err != nil {
		return nil, nil, err
	}
	m := map[string]string{}
	unreadable := map[string]bool{}
	var bad []string
	for _, r := range rows {
		key, err := s.open(r.Provider, r.Nonce, r.Ciphertext)
		if err != nil {
			unreadable[r.Provider] = true
			bad = append(bad, r.Provider)
			continue
		}
		m[r.Provider] = key
	}
	s.Keys.v.Store(&m)
	s.unreadable = unreadable
	return rows, bad, nil
}

// List reports every keyed provider, set or not.
func (s *KeyStore) List(ctx context.Context) ([]KeyState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, _, err := s.reload(ctx)
	if err != nil {
		return nil, err
	}
	byName := map[string]sqlcgen.ProviderKey{}
	for _, r := range rows {
		byName[r.Provider] = r
	}
	out := make([]KeyState, 0, len(KeyedProviders))
	for _, p := range KeyedProviders {
		st := KeyState{Provider: p, State: "unset"}
		if r, ok := byName[p]; ok {
			at := r.UpdatedAt
			st.UpdatedAt = &at
			st.Hint = r.Hint
			st.State = "set"
			if s.unreadable[p] {
				st.State = "unreadable"
			}
		}
		out = append(out, st)
	}
	return out, nil
}

func knownKeyed(provider string) bool {
	for _, p := range KeyedProviders {
		if p == provider {
			return true
		}
	}
	return false
}

// NormalizeProviderKey trims a pasted key and checks it is one line of printable characters. A Hardcover token pasted
// with its "Bearer " prefix is stored without it.
func NormalizeProviderKey(provider, key string) (string, error) {
	key = strings.TrimSpace(key)
	if provider == ProviderHardcover && len(key) > 7 && strings.EqualFold(key[:7], "bearer ") {
		key = strings.TrimSpace(key[7:])
	}
	if key == "" {
		return "", apperr.New(http.StatusUnprocessableEntity, "provider_key_invalid", "Enter a key.")
	}
	if len(key) > maxProviderKeyBytes {
		return "", apperr.New(http.StatusUnprocessableEntity, "provider_key_invalid", "The key is too long.")
	}
	for _, r := range key {
		if !unicode.IsPrint(r) {
			return "", apperr.New(http.StatusUnprocessableEntity, "provider_key_invalid", "The key must be a single line of text.")
		}
	}
	return key, nil
}

// KeyHint masks a key for display: the first and last four characters of a long key, only the last four of a
// medium one, and nothing for a short one (ADR-0132).
func KeyHint(key string) string {
	r := []rune(key)
	switch {
	case len(r) >= 16:
		return string(r[:4]) + "..." + string(r[len(r)-4:])
	case len(r) >= 8:
		return "..." + string(r[len(r)-4:])
	default:
		return ""
	}
}

// Set stores a provider's key, replacing any earlier one.
func (s *KeyStore) Set(ctx context.Context, provider, key string) (KeyState, error) {
	if !knownKeyed(provider) {
		return KeyState{}, apperr.New(http.StatusNotFound, "provider_not_found", "No such provider takes a key.")
	}
	key, err := NormalizeProviderKey(provider, key)
	if err != nil {
		return KeyState{}, err
	}
	nonce, ct, err := s.seal(provider, key)
	if err != nil {
		return KeyState{}, err
	}
	hint := KeyHint(key)
	s.mu.Lock()
	defer s.mu.Unlock()
	at, err := sqlcgen.New(s.pool).UpsertProviderKey(ctx, sqlcgen.UpsertProviderKeyParams{Provider: provider, Nonce: nonce, Ciphertext: ct, Hint: hint})
	if err != nil {
		return KeyState{}, err
	}
	if _, _, err := s.reload(ctx); err != nil {
		return KeyState{}, err
	}
	return KeyState{Provider: provider, State: "set", Hint: hint, UpdatedAt: &at}, nil
}

// Clear removes a provider's key. Clearing a key that is not set is not an error.
func (s *KeyStore) Clear(ctx context.Context, provider string) (KeyState, error) {
	if !knownKeyed(provider) {
		return KeyState{}, apperr.New(http.StatusNotFound, "provider_not_found", "No such provider takes a key.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := sqlcgen.New(s.pool).DeleteProviderKey(ctx, provider); err != nil {
		return KeyState{}, err
	}
	if _, _, err := s.reload(ctx); err != nil {
		return KeyState{}, err
	}
	return KeyState{Provider: provider, State: "unset"}, nil
}
