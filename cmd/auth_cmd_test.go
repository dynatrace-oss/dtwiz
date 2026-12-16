package cmd

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adrg/xdg"
	"github.com/dynatrace-oss/dtctl/sdk/session"

	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
	"github.com/dynatrace-oss/dtwiz/pkg/oauth"
)

// isolateAuth points dtwiz's and dtctl's config at a temp HOME and stores
// refresh tokens in files there, so no test touches the developer's config or
// keychain.
func isolateAuth(t *testing.T) {
	t.Helper()
	t.Cleanup(xdg.Reload) // runs after t.Setenv has restored the env
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("APPDATA", filepath.Join(home, "appdata"))
	t.Setenv(session.EnvConfig, "")
	t.Setenv(oauth.EnvTokenStorage, "file")
	xdg.Reload()
}

func setEnvironmentFlag(t *testing.T, value string) {
	t.Helper()
	orig := environmentFlag
	environmentFlag = value
	t.Cleanup(func() { environmentFlag = orig })
	t.Setenv("DT_ENVIRONMENT", "")
}

func TestSyncAuthVisibility(t *testing.T) {
	tests := []struct {
		name       string
		enabled    bool
		wantHidden bool
	}{
		{"flag off hides auth", false, true},
		{"flag on shows auth", true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			featureflags.SetCLIOverrideForTest(t, featureflags.OAuthLogin, tt.enabled)
			t.Cleanup(func() { authCmd.Hidden = true })

			// Act
			syncAuthVisibility()

			// Assert
			if authCmd.Hidden != tt.wantHidden {
				t.Errorf("authCmd.Hidden = %v, want %v", authCmd.Hidden, tt.wantHidden)
			}
		})
	}
}

func TestAuthCmd_HiddenByDefault(t *testing.T) {
	// Act
	hidden := authCmd.Hidden

	// Assert
	if !hidden {
		t.Error("expected auth to be hidden before the help func resolves the flag")
	}
}

func TestAuthCmds_FlagOff_ReturnExperimentalErrorWithoutLogin(t *testing.T) {
	for _, c := range []struct {
		name string
		run  func() error
	}{
		{"login", func() error { return authLoginCmd.RunE(authLoginCmd, nil) }},
		{"logout", func() error { return authLogoutCmd.RunE(authLogoutCmd, nil) }},
		{"status", func() error { return authStatusCmd.RunE(authStatusCmd, nil) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			// Arrange
			featureflags.ClearCLIOverrideForTest(t, featureflags.OAuthLogin)
			t.Setenv("DTWIZ_OAUTH_LOGIN", "")
			calls := stubOAuthLogin(t)
			setEnvironmentFlag(t, "https://abc12345.apps.dynatrace.com")

			// Act
			err := c.run()

			// Assert
			want := "auth is an experimental feature; enable it with --oauth-login or DTWIZ_OAUTH_LOGIN=true"
			if err == nil || err.Error() != want {
				t.Errorf("err = %v, want %q", err, want)
			}
			if *calls != 0 {
				t.Error("login ran with the flag off")
			}
		})
	}
}

// stubOAuthLogin replaces the browser login and counts how often it runs. The
// stored session always refreshes, as a live one would, and provisioning
// succeeds against a fake IAM API.
func stubOAuthLogin(t *testing.T) *int {
	t.Helper()
	return stubOAuthLoginIAM(t, false)
}

// stubOAuthLoginIAM is stubOAuthLogin with an IAM API that answers 403 to
// everything when forbid is set. The first token it creates is
// testDtwizToken, later ones get a "-<n>" suffix. The tenant accepts every
// stored token.
func stubOAuthLoginIAM(t *testing.T, forbid bool) *int {
	t.Helper()
	tokens := 0
	iam := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case forbid:
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"code":403,"message":"Permission denied"}}`))
		case strings.HasSuffix(r.URL.Path, "/service-users"):
			_, _ = w.Write([]byte(`{"uuid":"test-user","groupUuid":"test-group"}`))
		case strings.HasSuffix(r.URL.Path, "/platform-token"):
			tokens++
			token := testDtwizToken
			if tokens > 1 {
				token = fmt.Sprintf("%s-%d", testDtwizToken, tokens)
			}
			_, _ = w.Write([]byte(`{"token":"` + token + `"}`))
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	t.Cleanup(iam.Close)

	calls := 0
	orig := newOAuthLoginClient
	newOAuthLoginClient = func() *oauth.Client {
		return oauth.NewWithAuthenticator(func(_ context.Context, cfg *session.OAuthConfig) (*session.TokenSet, error) {
			calls++
			return &session.TokenSet{
				AccessToken:  "test-access",
				RefreshToken: "test-refresh",
				ExpiresIn:    3600,
				ExpiresAt:    time.Now().Add(time.Hour),
				Scope:        strings.Join(cfg.Scopes, " "),
			}, nil
		}, func(_ *session.OAuthConfig, refreshToken string) (*session.TokenSet, error) {
			return &session.TokenSet{AccessToken: "test-access", RefreshToken: refreshToken}, nil
		}).WithAPI(iam.URL)
	}
	t.Cleanup(func() { newOAuthLoginClient = orig })
	stubCheckLoginToken(t, func(string, string) error { return nil })
	return &calls
}

// stubCheckLoginToken replaces the tenant check of dtwiz's stored token.
func stubCheckLoginToken(t *testing.T, check func(envURL, token string) error) {
	t.Helper()
	orig, origInterval := checkLoginToken, tokenWaitInterval
	checkLoginToken, tokenWaitInterval = check, time.Millisecond
	t.Cleanup(func() { checkLoginToken, tokenWaitInterval = orig, origInterval })
}

// captureAuthOutput returns what fn prints through display.Println, which
// writes to os.Stdout, and through the colored helpers, which write to
// color.Output.
func captureAuthOutput(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	orig := os.Stdout
	os.Stdout = w
	colored := captureOutput(t, fn)
	os.Stdout = orig
	_ = w.Close()
	plain, _ := io.ReadAll(r)
	return string(plain) + colored
}
