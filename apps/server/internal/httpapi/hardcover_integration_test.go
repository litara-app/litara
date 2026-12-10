package httpapi_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// fakeHardcover answers Hardcover's OAuth device flow and the me query with synthetic values. It records every form
// it receives. No live Hardcover request is made.
type fakeHardcover struct {
	mu       sync.Mutex
	forms    []url.Values
	paths    []string
	pending  int    // token polls answered authorization_pending before approval
	refuse   string // an OAuth error code answered instead of approval
	bearers  []string
	revoked  []string
	deviceNo int
	library  *fakeLibrary // answers the push's queries and changes when set (ADR-0170)
}

func (f *fakeHardcover) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/graphql" {
			f.bearers = append(f.bearers, r.Header.Get("Authorization"))
			body, _ := io.ReadAll(r.Body)
			if f.library != nil && !strings.Contains(string(body), "me {") {
				f.library.serve(t, w, body)
				return
			}
			_, _ = io.WriteString(w, `{"data":{"me":[{"id":42,"username":"jaredreads"}]}}`)
			return
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("form: %v", err)
		}
		f.forms = append(f.forms, r.PostForm)
		f.paths = append(f.paths, r.URL.Path)
		switch r.URL.Path {
		case "/oauth2/device":
			f.deviceNo++
			_ = json.NewEncoder(w).Encode(map[string]any{"device_code": "device-secret-" + string(rune('0'+f.deviceNo)), "user_code": "ABCD-EFGH",
				"verification_uri": "https://hardcover.example/device", "verification_uri_complete": "https://hardcover.example/device?code=ABCD-EFGH",
				"expires_in": 600, "interval": 5})
		case "/oauth2/token":
			if f.refuse != "" {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": f.refuse})
				return
			}
			if r.PostForm.Get("grant_type") == "refresh_token" {
				_, _ = io.WriteString(w, `{"access_token":"access-2","expires_in":3600}`)
				return
			}
			if f.pending > 0 {
				f.pending--
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"error":"authorization_pending"}`)
				return
			}
			_, _ = io.WriteString(w, `{"access_token":"access-1","refresh_token":"refresh-1","expires_in":3600,"token_type":"Bearer","scope":"read:library write:library"}`)
		case "/oauth2/revoke":
			f.revoked = append(f.revoked, r.PostForm.Get("token"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
}

func (f *fakeHardcover) tokenPolls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, p := range f.paths {
		if p == "/oauth2/token" {
			n++
		}
	}
	return n
}

// ADR-0169: each person connects their own Hardcover account with the device sign-in, chooses what syncs each way
// (everything starts off), and can disconnect. Tokens never appear in an answer or in the database in the clear.
func TestHardcoverDeviceSignInPerPerson(t *testing.T) {
	fake := &fakeHardcover{pending: 1}
	srv := httptest.NewServer(fake.handler(t))
	defer srv.Close()
	e := apitest.New(t, apitest.Options{HardcoverClientID: "litara-public-client"})
	e.Hardcover.OAuthBase, e.Hardcover.GraphQL = srv.URL+"/oauth2", srv.URL+"/v1/graphql"
	a := e.Login("fixture-user-a", "phone").AccessToken
	b := e.Login("fixture-user-b", "phone").AccessToken

	get := func(tok string) (wire.HardcoverAccount, apitest.Response) {
		t.Helper()
		var acct wire.HardcoverAccount
		r := e.Do("GET", "/hardcover", tok, nil)
		if r.StatusCode == http.StatusOK {
			r.JSON(t, &acct)
		}
		return acct, r
	}
	call := func(method, path, tok string, body any) wire.HardcoverAccount {
		t.Helper()
		r := e.Do(method, path, tok, body)
		if r.StatusCode != http.StatusOK {
			t.Fatalf("%s %s: %d %s", method, path, r.StatusCode, r.Body)
		}
		var acct wire.HardcoverAccount
		r.JSON(t, &acct)
		return acct
	}

	if acct, r := get(a); r.StatusCode != http.StatusOK || acct.State != "disconnected" || acct.Sync.Push.Status || acct.Sync.Pull.Rating {
		t.Fatalf("start: %d %+v", r.StatusCode, acct)
	}
	if _, r := get(""); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("signed out: %d", r.StatusCode)
	}

	started := call("POST", "/hardcover/sign-in", a, nil)
	if started.State != "pending" || started.SignIn == nil || started.SignIn.UserCode != "ABCD-EFGH" ||
		started.SignIn.VerificationURIComplete == nil || started.SignIn.Interval != 5 {
		t.Fatalf("sign-in: %+v", started)
	}
	if f := fake.forms[0]; f.Get("client_id") != "litara-public-client" || !strings.Contains(f.Get("scope"), "write:library") {
		t.Fatalf("device request: %v", f)
	}

	// The first check asks Hardcover; one sooner than the interval does not.
	if acct := call("POST", "/hardcover/sign-in/check", a, nil); acct.State != "pending" {
		t.Fatalf("first check: %+v", acct)
	}
	call("POST", "/hardcover/sign-in/check", a, nil)
	if n := fake.tokenPolls(); n != 1 {
		t.Fatalf("token polls before the interval: %d, want 1", n)
	}
	e.Clock.Advance(6 * time.Second)
	done := call("POST", "/hardcover/sign-in/check", a, nil)
	if done.State != "connected" || done.Username == nil || *done.Username != "jaredreads" || done.SignIn != nil || done.ConnectedAt == nil {
		t.Fatalf("approved: %+v", done)
	}
	last := fake.forms[len(fake.forms)-1]
	if last.Get("grant_type") != "urn:ietf:params:oauth:grant-type:device_code" || last.Get("device_code") != "device-secret-1" {
		t.Fatalf("token request: %v", last)
	}
	if fake.bearers[0] != "Bearer access-1" {
		t.Fatalf("me query auth: %q", fake.bearers[0])
	}

	// Tokens are sealed: neither token appears in an answer or in the stored row.
	if r := e.Do("GET", "/hardcover", a, nil); strings.Contains(string(r.Body), "access-1") || strings.Contains(string(r.Body), "refresh-1") {
		t.Fatalf("token in answer: %s", r.Body)
	}
	var stored []byte
	if err := e.Pool.QueryRow(t.Context(), "SELECT tokens FROM hardcover_accounts").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(stored), "access-1") || strings.Contains(string(stored), "refresh-1") {
		t.Fatal("tokens stored in the clear")
	}
	var userA uuid.UUID
	if err := e.Pool.QueryRow(t.Context(), "SELECT id FROM users WHERE username = 'fixture-user-a'").Scan(&userA); err != nil {
		t.Fatal(err)
	}
	if tok, err := e.Hardcover.AccessToken(t.Context(), userA); err != nil || tok != "access-1" {
		t.Fatalf("access token: %q %v", tok, err)
	}

	// Close to running out, the access token is refreshed; Hardcover kept the refresh token.
	e.Clock.Advance(time.Hour)
	if tok, err := e.Hardcover.AccessToken(t.Context(), userA); err != nil || tok != "access-2" {
		t.Fatalf("refreshed token: %q %v", tok, err)
	}
	if f := fake.forms[len(fake.forms)-1]; f.Get("refresh_token") != "refresh-1" || f.Get("client_id") != "litara-public-client" {
		t.Fatalf("refresh request: %v", f)
	}
	a = e.Login("fixture-user-a", "phone").AccessToken // the hour also ran out the test sessions
	b = e.Login("fixture-user-b", "phone").AccessToken

	// Another person sees only their own, which is not connected.
	if acct, _ := get(b); acct.State != "disconnected" || acct.Username != nil {
		t.Fatalf("person b: %+v", acct)
	}

	// Sync choices, per direction, per person.
	choice := wire.HardcoverSync{Push: wire.HardcoverPush{Status: true, Progress: true, Rating: true}, Pull: wire.HardcoverPull{Dates: true}}
	if acct := call("PUT", "/hardcover/sync", a, choice); acct.Sync != choice {
		t.Fatalf("sync choices: %+v", acct.Sync)
	}
	if acct, _ := get(b); acct.Sync != (wire.HardcoverSync{}) {
		t.Fatalf("person b's choices changed: %+v", acct.Sync)
	}

	// Disconnecting revokes the refresh token, forgets the tokens and keeps the choices.
	gone := call("DELETE", "/hardcover", a, nil)
	if gone.State != "disconnected" || gone.Username != nil || gone.Sync != choice {
		t.Fatalf("disconnected: %+v", gone)
	}
	if len(fake.revoked) != 1 || fake.revoked[0] != "refresh-1" {
		t.Fatalf("revoked: %v", fake.revoked)
	}

	// A declined sign-in ends with a reason and nothing connected.
	fake.refuse = "access_denied"
	call("POST", "/hardcover/sign-in", b, nil)
	if acct := call("POST", "/hardcover/sign-in/check", b, nil); acct.State != "disconnected" || acct.LastError == nil || !strings.Contains(*acct.LastError, "declined") {
		t.Fatalf("declined: %+v", acct)
	}
	// An expired code ends without asking Hardcover.
	fake.refuse = ""
	call("POST", "/hardcover/sign-in", b, nil)
	polls := fake.tokenPolls()
	e.Clock.Advance(11 * time.Minute)
	if acct := call("POST", "/hardcover/sign-in/check", b, nil); acct.State != "disconnected" || acct.LastError == nil || !strings.Contains(*acct.LastError, "expired") {
		t.Fatalf("expired: %+v", acct)
	}
	if fake.tokenPolls() != polls {
		t.Fatal("an expired code was still sent to Hardcover")
	}
}

// Without a Hardcover app id the feature says so, and sign-in is refused without contacting anyone.
func TestHardcoverUnavailableWithoutAClientID(t *testing.T) {
	e := apitest.New(t)
	user := e.Login("fixture-user-a", "phone").AccessToken
	var acct wire.HardcoverAccount
	e.Do("GET", "/hardcover", user, nil).JSON(t, &acct)
	if acct.State != "unavailable" {
		t.Fatalf("state: %+v", acct)
	}
	if r := e.Do("POST", "/hardcover/sign-in", user, nil); r.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("sign-in without an app id: %d %s", r.StatusCode, r.Body)
	}
}
