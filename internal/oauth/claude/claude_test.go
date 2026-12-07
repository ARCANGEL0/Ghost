package claude

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/swadhinbiswas/ghost/internal/oauth"
)

func TestSplitAuthorizationCode(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantCode  string
		wantState string
	}{
		{"with state", "abc123#state456", "abc123", "state456"},
		{"without state", "abc123", "abc123", ""},
		{"trims whitespace", " abc123#state456 \n", "abc123", "state456"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			code, state := splitAuthorizationCode(test.input)
			if code != test.wantCode || state != test.wantState {
				t.Fatalf("got (%q, %q), want (%q, %q)", code, state, test.wantCode, test.wantState)
			}
		})
	}
}

func TestNewPKCE(t *testing.T) {
	pkce, err := NewPKCE()
	if err != nil {
		t.Fatalf("NewPKCE: %v", err)
	}
	if len(pkce.Verifier) < 43 {
		t.Fatalf("verifier too short: %d", len(pkce.Verifier))
	}
	sum := sha256.Sum256([]byte(pkce.Verifier))
	want := base64.RawURLEncoding.EncodeToString(sum[:])
	if pkce.Challenge != want {
		t.Fatalf("challenge = %q, want %q", pkce.Challenge, want)
	}
	if strings.Contains(pkce.Challenge, "=") {
		t.Fatalf("challenge must be unpadded")
	}
}

func TestSignInURL(t *testing.T) {
	pkce, err := NewPKCE()
	if err != nil {
		t.Fatal(err)
	}
	raw := SignInURL(pkce, "state-1")
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse URL: %v", err)
	}
	if parsed.Host != "claude.ai" || parsed.Path != "/oauth/authorize" {
		t.Fatalf("unexpected URL: %s", raw)
	}
	q := parsed.Query()
	for key, want := range map[string]string{
		"client_id":             ClientID,
		"response_type":         "code",
		"redirect_uri":          redirectURI,
		"scope":                 Scopes,
		"code_challenge":        pkce.Challenge,
		"code_challenge_method": "S256",
		"state":                 "state-1",
	} {
		if got := q.Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestParseCredentials(t *testing.T) {
	raw, err := json.Marshal(map[string]any{
		"claudeAiOauth": map[string]any{
			"accessToken":  "access-1",
			"refreshToken": "refresh-1",
			"expiresAt":    int64(1_900_000_000_000),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	token, ok := parseCredentials(raw)
	if !ok {
		t.Fatal("expected credentials to parse")
	}
	if token.AccessToken != "access-1" || token.RefreshToken != "refresh-1" {
		t.Fatalf("unexpected token: %+v", token)
	}
	if token.ExpiresAt != 1_900_000_000 {
		t.Fatalf("ExpiresAt = %d, want seconds", token.ExpiresAt)
	}
}

func TestParseCredentialsRejectsEmpty(t *testing.T) {
	if _, ok := parseCredentials([]byte(`{"claudeAiOauth":{}}`)); ok {
		t.Fatal("expected empty credentials to be rejected")
	}
	if _, ok := parseCredentials([]byte(`not json`)); ok {
		t.Fatal("expected invalid JSON to be rejected")
	}
}

func TestExchange(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if got := r.Header.Get("anthropic-beta"); got != BetaHeader {
			t.Errorf("anthropic-beta = %q, want %q", got, BetaHeader)
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if body["grant_type"] != "authorization_code" {
			t.Errorf("grant_type = %q", body["grant_type"])
		}
		if body["code"] != "the-code" || body["state"] != "the-state" {
			t.Errorf("code/state = %q/%q", body["code"], body["state"])
		}
		if body["code_verifier"] != "verifier-1" {
			t.Errorf("code_verifier = %q", body["code_verifier"])
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":  "new-access",
			"refresh_token": "new-refresh",
			"expires_in":    3600,
		})
	}))
	defer server.Close()

	restore := overrideEndpoints(server.URL)
	defer restore()

	token, err := Exchange(context.Background(), "the-code#the-state", "verifier-1")
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	if token.AccessToken != "new-access" || token.RefreshToken != "new-refresh" {
		t.Fatalf("unexpected token: %+v", token)
	}
	if token.ExpiresAt == 0 {
		t.Fatal("expected ExpiresAt to be set")
	}
}

func TestRefreshFallsBackToSecondEndpoint(t *testing.T) {
	calls := 0
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		http.Error(w, "gone", http.StatusNotFound)
	}))
	defer first.Close()
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":  "rotated-access",
			"refresh_token": "rotated-refresh",
			"expires_in":    3600,
		})
	}))
	defer second.Close()

	restore := overrideEndpoints(first.URL, second.URL)
	defer restore()

	token, err := Refresh(context.Background(), "old-refresh")
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
	if token.RefreshToken != "rotated-refresh" {
		t.Fatalf("refresh token = %q", token.RefreshToken)
	}
}

func TestUpdateDiskToken(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	path := filepath.Join(dir, ".credentials.json")

	original := map[string]any{
		"claudeAiOauth": map[string]any{
			"accessToken":      "old-access",
			"refreshToken":     "old-refresh",
			"expiresAt":        int64(1_900_000_000_000),
			"subscriptionType": "max",
		},
		"unrelated": "kept",
	}
	data, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	token := &oauth.Token{
		AccessToken:  "new-access",
		RefreshToken: "new-refresh",
		ExpiresAt:    1_900_000_100,
	}
	if !UpdateDiskToken("old-refresh", token) {
		t.Fatal("expected update to succeed")
	}

	updated, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(updated, &root); err != nil {
		t.Fatal(err)
	}
	auth := root["claudeAiOauth"].(map[string]any)
	if auth["accessToken"] != "new-access" || auth["refreshToken"] != "new-refresh" {
		t.Fatalf("unexpected credentials: %+v", auth)
	}
	if auth["subscriptionType"] != "max" || root["unrelated"] != "kept" {
		t.Fatal("unrelated fields were dropped")
	}
	if auth["expiresAt"] != float64(1_900_000_100_000) {
		t.Fatalf("expiresAt = %v, want milliseconds", auth["expiresAt"])
	}

	if UpdateDiskToken("stale-refresh", token) {
		t.Fatal("expected update to be skipped for a mismatched refresh token")
	}
}

func overrideEndpoints(endpoints ...string) func() {
	previous := tokenEndpoints
	tokenEndpoints = endpoints
	return func() { tokenEndpoints = previous }
}
