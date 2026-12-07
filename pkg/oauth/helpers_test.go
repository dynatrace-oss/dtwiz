package oauth

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/adrg/xdg"
	"github.com/dynatrace-oss/dtctl/sdk/session"
	"github.com/zalando/go-keyring"
)

const testEnv = "https://abc12345.apps.dynatrace.com"

// isolate points dtwiz's and dtctl's config at a temp HOME and replaces the OS
// keyring with an in-memory one, so no test touches the developer's config or
// keychain. It returns dtwiz's config directory, which does not exist yet.
func isolate(t *testing.T) string {
	t.Helper()
	// Registered first so it runs last, after t.Setenv has restored the env.
	t.Cleanup(xdg.Reload)

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("APPDATA", filepath.Join(home, "appdata"))
	t.Setenv(session.EnvConfig, "")
	t.Setenv("DTWIZ_TOKEN_STORAGE", "")
	t.Setenv("DTWIZ_OAUTH_CLIENT_ID", "")
	xdg.Reload()
	keyring.MockInit()

	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatalf("user config dir: %v", err)
	}
	return filepath.Join(dir, "dtwiz")
}

// fakeAuth records calls instead of opening a browser or calling SSO. Browser
// logins grant the requested scopes minus drop and issue refresh. Refreshes
// fail with refreshErr, or return rotated as the new refresh token when set.
type fakeAuth struct {
	calls   int
	lastCfg *session.OAuthConfig
	err     error
	drop    []string
	refresh string

	refreshes   int
	refreshedBy string
	refreshErr  error
	rotated     string
	// access is the access token refreshes return; "test-access" when empty.
	access string
}

// client returns a Client backed by f.
func (f *fakeAuth) client() *Client {
	return NewWithAuthenticator(f.authenticate, f.refreshToken)
}

func (f *fakeAuth) refreshToken(_ *session.OAuthConfig, refreshToken string) (*session.TokenSet, error) {
	f.refreshes++
	f.refreshedBy = refreshToken
	if f.refreshErr != nil {
		return nil, f.refreshErr
	}
	next := refreshToken
	if f.rotated != "" {
		next = f.rotated
	}
	access := f.access
	if access == "" {
		access = "test-access"
	}
	return &session.TokenSet{AccessToken: access, RefreshToken: next}, nil
}

func (f *fakeAuth) authenticate(_ context.Context, cfg *session.OAuthConfig) (*session.TokenSet, error) {
	f.calls++
	f.lastCfg = cfg
	if f.err != nil {
		return nil, f.err
	}
	var granted []string
	for _, s := range cfg.Scopes {
		if !slices.Contains(f.drop, s) {
			granted = append(granted, s)
		}
	}
	refresh := f.refresh
	if refresh == "" {
		refresh = "test-refresh"
	}
	return &session.TokenSet{
		AccessToken:  "test-access",
		RefreshToken: refresh,
		TokenType:    "Bearer",
		ExpiresIn:    3600,
		ExpiresAt:    time.Now().Add(time.Hour),
		Scope:        strings.Join(granted, " "),
	}, nil
}

// storedRefreshToken returns the refresh token in the keyring for host.
func storedRefreshToken(t *testing.T, host string) (string, bool) {
	t.Helper()
	token, err := keyring.Get("dtwiz", host)
	return token, err == nil
}

// readIndex returns dtwiz's auth config as raw JSON objects.
func readIndex(t *testing.T, dir string) []map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "auth.json"))
	if err != nil {
		t.Fatalf("read auth config: %v", err)
	}
	var ix struct {
		Sessions []map[string]any `json:"sessions"`
	}
	if err := json.Unmarshal(data, &ix); err != nil {
		t.Fatalf("parse auth config: %v", err)
	}
	return ix.Sessions
}

// writeDtctlContext writes a dtctl config with one current context.
func writeDtctlContext(t *testing.T, environment string) {
	t.Helper()
	cfg := session.NewConfig()
	cfg.SetContext("prod", environment, "prod-oauth")
	cfg.CurrentContext = "prod"
	if err := cfg.SaveTo(session.DefaultConfigPath()); err != nil {
		t.Fatalf("write dtctl config: %v", err)
	}
}
