package httpapi_test

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ADR-0132: provider keys are administrator-only, write-only and masked, apply without a restart, and a key stored
// under another server secret is reported unreadable rather than used or deleted.
func TestProviderKeysAreWriteOnlyAndMasked(t *testing.T) {
	e := apitest.New(t)
	const token = "hc_live_0123456789abcdefSECRETPART"

	status(t, e.Do("GET", "/admin/provider-keys", "", nil), 401, "")
	user := e.Login("fixture-user-a", "phone")
	status(t, e.Do("GET", "/admin/provider-keys", user.AccessToken, nil), 403, "admin_required")
	status(t, e.Do("PUT", "/admin/provider-keys/hardcover", user.AccessToken, map[string]string{"key": token}), 403, "admin_required")
	admin := e.Login("fixture-admin", "desk").AccessToken

	var list wire.ProviderKeyList
	r := e.Do("GET", "/admin/provider-keys", admin, nil)
	status(t, r, 200, "")
	r.JSON(t, &list)
	if len(list.Items) != 3 {
		t.Fatalf("items: %+v", list.Items)
	}
	for _, it := range list.Items {
		if it.State != "unset" || it.Hint != "" {
			t.Fatalf("fresh server: %+v", it)
		}
	}

	r = e.Do("PUT", "/admin/provider-keys/hardcover", admin, map[string]string{"key": "Bearer " + token})
	status(t, r, 200, "")
	var saved wire.ProviderKey
	r.JSON(t, &saved)
	if saved.State != "set" || saved.Hint != "hc_l...PART" || saved.UpdatedAt == nil {
		t.Fatalf("saved: %+v", saved)
	}
	if got := e.ProviderKeys.Keys.Get(metadata.ProviderHardcover); got != token {
		t.Fatalf("live key %q", got)
	}
	r = e.Do("GET", "/admin/provider-keys", admin, nil)
	if bytes.Contains(r.Body, []byte("SECRET")) {
		t.Fatalf("list reveals the key: %s", r.Body)
	}
	var stored []byte
	if err := e.Pool.QueryRow(context.Background(), "SELECT ciphertext FROM provider_keys WHERE provider = 'hardcover'").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(stored, []byte("SECRET")) {
		t.Fatal("database holds the key in plain text")
	}

	status(t, e.Do("PUT", "/admin/provider-keys/hardcover", admin, map[string]string{"key": "two\nlines"}), 422, "provider_key_invalid")
	status(t, e.Do("PUT", "/admin/provider-keys/audnexus", admin, map[string]string{"key": "x"}), 422, "")

	// Another server secret cannot open it: reported unreadable, not used, not deleted.
	other, err := metadata.NewKeyStore(e.Pool, bytes.Repeat([]byte{9}, 32))
	if err != nil {
		t.Fatal(err)
	}
	bad, err := other.Load(context.Background())
	if err != nil || len(bad) != 1 || bad[0] != metadata.ProviderHardcover || other.Keys.Get(metadata.ProviderHardcover) != "" {
		t.Fatalf("load with another secret: %v %v", bad, err)
	}
	states, _ := other.List(context.Background())
	if states[0].Provider != metadata.ProviderHardcover || states[0].State != "unreadable" {
		t.Fatalf("states: %+v", states)
	}

	r = e.Do("DELETE", "/admin/provider-keys/hardcover", admin, nil)
	status(t, r, 200, "")
	if e.ProviderKeys.Keys.Get(metadata.ProviderHardcover) != "" {
		t.Fatal("key still live after clearing")
	}
	status(t, e.Do("DELETE", "/admin/provider-keys/hardcover", admin, nil), 200, "")
	if r := e.Do("GET", "/admin/provider-keys", admin, nil); !strings.Contains(string(r.Body), `"unset"`) || r.StatusCode != http.StatusOK {
		t.Fatalf("after clear: %s", r.Body)
	}
}
