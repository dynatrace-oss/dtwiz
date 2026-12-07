package cmd

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adrg/xdg"
	"github.com/dynatrace-oss/dtctl/sdk/session"

	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
	"github.com/dynatrace-oss/dtwiz/pkg/oauthlogin"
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
	t.Setenv(oauthlogin.EnvTokenStorage, "file")
	xdg.Reload()
}

// stubOAuthLogin replaces the browser login and counts how often it runs. The
// stored session always refreshes, as a live one would.
func stubOAuthLogin(t *testing.T) *int {
	t.Helper()
	calls := 0
	orig := newOAuthLoginClient
	newOAuthLoginClient = func() *oauthlogin.Client {
		return oauthlogin.NewWithAuthenticator(func(_ context.Context, cfg *session.OAuthConfig) (*session.TokenSet, error) {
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
		})
	}
	t.Cleanup(func() { newOAuthLoginClient = orig })
	return &calls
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

func TestAuthLoginCmd_NoEnvironmentNoDtctl_ReturnsError(t *testing.T) {
	// Arrange
	featureflags.SetCLIOverrideForTest(t, featureflags.OAuthLogin, true)
	isolateAuth(t)
	calls := stubOAuthLogin(t)
	setEnvironmentFlag(t, "")

	// Act
	err := authLoginCmd.RunE(authLoginCmd, nil)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "DT_ENVIRONMENT") {
		t.Errorf("err = %v, want a hint naming DT_ENVIRONMENT", err)
	}
	if *calls != 0 {
		t.Error("login ran without an environment")
	}
}

func TestAuthLoginCmd_NoEnvironment_UsesDtctlCurrentContext(t *testing.T) {
	// Arrange
	featureflags.SetCLIOverrideForTest(t, featureflags.OAuthLogin, true)
	isolateAuth(t)
	cfg := session.NewConfig()
	cfg.SetContext("prod", "https://abc12345.apps.dynatrace.com", "prod-oauth")
	cfg.CurrentContext = "prod"
	if err := cfg.SaveTo(session.DefaultConfigPath()); err != nil {
		t.Fatalf("write dtctl config: %v", err)
	}
	calls := stubOAuthLogin(t)
	setEnvironmentFlag(t, "")
	authLoginCmd.SetContext(context.Background())

	// Act
	err := authLoginCmd.RunE(authLoginCmd, nil)

	// Assert
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if *calls != 1 {
		t.Errorf("browser login ran %d times, want 1", *calls)
	}
	assertLoggedIn(t, "https://abc12345.apps.dynatrace.com")
}

func TestAuthLoginCmd_ClassicURL_StoresPlatformURL(t *testing.T) {
	// Arrange
	featureflags.SetCLIOverrideForTest(t, featureflags.OAuthLogin, true)
	isolateAuth(t)
	stubOAuthLogin(t)
	setEnvironmentFlag(t, "https://abc12345.live.dynatrace.com")
	authLoginCmd.SetContext(context.Background())

	// Act
	err := authLoginCmd.RunE(authLoginCmd, nil)

	// Assert
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	assertLoggedIn(t, "https://abc12345.apps.dynatrace.com")
}

func TestAuthLogoutCmd_RemovesSession(t *testing.T) {
	// Arrange
	featureflags.SetCLIOverrideForTest(t, featureflags.OAuthLogin, true)
	isolateAuth(t)
	stubOAuthLogin(t)
	setEnvironmentFlag(t, "https://abc12345.apps.dynatrace.com")
	authLoginCmd.SetContext(context.Background())
	if err := authLoginCmd.RunE(authLoginCmd, nil); err != nil {
		t.Fatalf("login: %v", err)
	}

	// Act
	err := authLogoutCmd.RunE(authLogoutCmd, nil)

	// Assert
	if err != nil {
		t.Fatalf("logout: %v", err)
	}
	if sessions, _ := oauthlogin.List(); len(sessions) != 0 {
		t.Errorf("sessions after logout: %+v", sessions)
	}
}

func TestAuthLogoutCmd_NotLoggedIn_Succeeds(t *testing.T) {
	// Arrange
	featureflags.SetCLIOverrideForTest(t, featureflags.OAuthLogin, true)
	isolateAuth(t)
	setEnvironmentFlag(t, "")

	// Act
	err := authLogoutCmd.RunE(authLogoutCmd, nil)

	// Assert
	if err != nil {
		t.Errorf("logout: %v, want nil", err)
	}
}

// assertLoggedIn fails unless dtwiz has exactly one session, for environment.
func assertLoggedIn(t *testing.T, environment string) {
	t.Helper()
	sessions, err := oauthlogin.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(sessions) != 1 || sessions[0].Environment != environment {
		t.Errorf("sessions = %+v, want one for %s", sessions, environment)
	}
}
