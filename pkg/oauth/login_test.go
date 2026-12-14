package oauth

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/dynatrace-oss/dtctl/sdk/session"
	"github.com/zalando/go-keyring"
)

func TestLogin_NoConfig_StoresSessionInDtwizConfigAndKeyring(t *testing.T) {
	// Arrange
	dir := isolate(t)
	auth := &fakeAuth{}
	client := auth.client()

	// Act
	s, err := client.Login(context.Background(), testEnv)

	// Assert
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if s.Reused || s.Environment != testEnv {
		t.Errorf("unexpected session %+v", s)
	}
	if token, ok := storedRefreshToken(t, "abc12345.apps.dynatrace.com"); !ok || token != "test-refresh" {
		t.Errorf("refresh token not stored in the keyring")
	}
	sessions := readIndex(t, dir)
	if len(sessions) != 1 || sessions[0]["environment"] != testEnv || sessions[0]["storage"] != "keyring" {
		t.Errorf("unexpected auth config %v", sessions)
	}
	for _, v := range sessions[0] {
		if s, ok := v.(string); ok && strings.Contains(s, "test-") {
			t.Errorf("auth config holds a token: %v", sessions[0])
		}
	}
}

func TestLogin_DoesNotWriteDtctlConfig(t *testing.T) {
	// Arrange
	isolate(t)
	auth := &fakeAuth{}
	client := auth.client()

	// Act
	_, err := client.Login(context.Background(), testEnv)

	// Assert
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if _, err := os.Stat(session.DefaultConfigPath()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("dtctl config was written (stat err = %v)", err)
	}
}

func TestLogin_UsesDtwizClientForEachStage(t *testing.T) {
	tests := []struct {
		env      string
		clientID string
	}{
		{"https://abc12345.apps.dynatrace.com", "dt0s12.dtwiz-prod"},
		{"https://abc12345.dev.apps.dynatracelabs.com", "dt0s12.dtwiz-dev"},
		{"https://abc12345.sprint.apps.dynatracelabs.com", "dt0s12.dtwiz-sprint"},
	}
	for _, tt := range tests {
		t.Run(tt.clientID, func(t *testing.T) {
			// Arrange
			isolate(t)
			auth := &fakeAuth{}
			client := auth.client()

			// Act
			_, err := client.Login(context.Background(), tt.env)

			// Assert
			if err != nil {
				t.Fatalf("Login: %v", err)
			}
			if auth.lastCfg.ClientID != tt.clientID {
				t.Errorf("client ID = %q, want %q", auth.lastCfg.ClientID, tt.clientID)
			}
			if !slices.Equal(auth.lastCfg.Scopes, Scopes) {
				t.Errorf("scopes = %v, want %v", auth.lastCfg.Scopes, Scopes)
			}
		})
	}
}

func TestLogin_ClientIDEnvOverride(t *testing.T) {
	// Arrange
	isolate(t)
	t.Setenv(EnvClientID, "dt0s12.custom")
	auth := &fakeAuth{}
	client := auth.client()

	// Act
	_, err := client.Login(context.Background(), testEnv)

	// Assert
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if auth.lastCfg.ClientID != "dt0s12.custom" {
		t.Errorf("client ID = %q, want dt0s12.custom", auth.lastCfg.ClientID)
	}
}

func TestLogin_Twice_ReusesSessionWithoutBrowser(t *testing.T) {
	// Arrange
	isolate(t)
	auth := &fakeAuth{}
	client := auth.client()
	if _, err := client.Login(context.Background(), testEnv); err != nil {
		t.Fatalf("first Login: %v", err)
	}

	// Act
	s, err := client.Login(context.Background(), "https://abc12345.apps.dynatrace.com/")

	// Assert
	if err != nil {
		t.Fatalf("second Login: %v", err)
	}
	if !s.Reused || auth.calls != 1 {
		t.Errorf("Reused = %v, browser logins = %d; want reuse and 1 login", s.Reused, auth.calls)
	}
	if auth.refreshes != 1 || auth.refreshedBy != "test-refresh" {
		t.Errorf("refreshes = %d with %q; want 1 with the stored token", auth.refreshes, auth.refreshedBy)
	}
}

func TestLogin_SSORejectsStoredSession_LogsInAgain(t *testing.T) {
	// Arrange
	dir := isolate(t)
	auth := &fakeAuth{}
	client := auth.client()
	if _, err := client.Login(context.Background(), testEnv); err != nil {
		t.Fatalf("first Login: %v", err)
	}
	auth.refreshErr = errors.New("token refresh failed: 400 Bad Request - invalid_grant")
	auth.refresh = "test-refresh-new"

	// Act
	s, err := client.Login(context.Background(), testEnv)

	// Assert
	if err != nil {
		t.Fatalf("second Login: %v", err)
	}
	if s.Reused || auth.calls != 2 {
		t.Errorf("Reused = %v, browser logins = %d; want a new login", s.Reused, auth.calls)
	}
	if token, _ := storedRefreshToken(t, "abc12345.apps.dynatrace.com"); token != "test-refresh-new" {
		t.Errorf("stored refresh token is not the new login's")
	}
	if n := len(readIndex(t, dir)); n != 1 {
		t.Errorf("auth config has %d sessions, want 1", n)
	}
}

func TestLogin_SSORotatesRefreshToken_StoresNewToken(t *testing.T) {
	// Arrange
	isolate(t)
	auth := &fakeAuth{}
	client := auth.client()
	if _, err := client.Login(context.Background(), testEnv); err != nil {
		t.Fatalf("first Login: %v", err)
	}
	auth.rotated = "test-refresh-rotated"

	// Act
	s, err := client.Login(context.Background(), testEnv)

	// Assert
	if err != nil {
		t.Fatalf("second Login: %v", err)
	}
	if !s.Reused || auth.calls != 1 {
		t.Errorf("Reused = %v, browser logins = %d; want reuse", s.Reused, auth.calls)
	}
	if token, _ := storedRefreshToken(t, "abc12345.apps.dynatrace.com"); token != "test-refresh-rotated" {
		t.Errorf("rotated refresh token was not stored")
	}
}

func TestLogin_RefreshTokenMissingFromKeyring_LogsInAgain(t *testing.T) {
	// Arrange
	isolate(t)
	auth := &fakeAuth{}
	client := auth.client()
	if _, err := client.Login(context.Background(), testEnv); err != nil {
		t.Fatalf("first Login: %v", err)
	}
	deleteKeyringToken(t, "abc12345.apps.dynatrace.com")

	// Act
	s, err := client.Login(context.Background(), testEnv)

	// Assert
	if err != nil {
		t.Fatalf("second Login: %v", err)
	}
	if s.Reused || auth.calls != 2 {
		t.Errorf("Reused = %v, browser logins = %d; want a new login", s.Reused, auth.calls)
	}
}

func TestLogin_ScopeNotGranted_ReportedByMissingScopes(t *testing.T) {
	// Arrange
	isolate(t)
	auth := &fakeAuth{drop: []string{"platform-token:tokens:write"}}
	client := auth.client()

	// Act
	s, err := client.Login(context.Background(), testEnv)

	// Assert
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if got := MissingScopes(s); !slices.Equal(got, []string{"platform-token:tokens:write"}) {
		t.Errorf("MissingScopes = %v", got)
	}
}

func TestLogin_FileStorage_WritesUserOnlyTokenFile(t *testing.T) {
	// Arrange
	dir := isolate(t)
	t.Setenv(EnvTokenStorage, "file")
	auth := &fakeAuth{}
	client := auth.client()

	// Act
	_, err := client.Login(context.Background(), testEnv)

	// Assert
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	path := filepath.Join(dir, "tokens", "abc12345.apps.dynatrace.com")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("token file: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("token file mode = %v, want 0600", info.Mode().Perm())
	}
	if _, ok := storedRefreshToken(t, "abc12345.apps.dynatrace.com"); ok {
		t.Error("token also stored in the keyring")
	}
	if got := readIndex(t, dir)[0]["storage"]; got != "file" {
		t.Errorf("storage = %v, want file", got)
	}
}

func TestLogin_InvalidEnvironment_ReturnsErrorWithoutBrowser(t *testing.T) {
	for _, env := range []string{"", "https://example.com"} {
		t.Run(env, func(t *testing.T) {
			// Arrange
			isolate(t)
			auth := &fakeAuth{}
			client := auth.client()

			// Act
			_, err := client.Login(context.Background(), env)

			// Assert
			if err == nil {
				t.Error("expected an error")
			}
			if auth.calls != 0 {
				t.Error("browser login ran")
			}
		})
	}
}

func TestLogin_AuthFails_WritesNothing(t *testing.T) {
	// Arrange
	dir := isolate(t)
	auth := &fakeAuth{err: errors.New("cancelled")}
	client := auth.client()

	// Act
	_, err := client.Login(context.Background(), testEnv)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Errorf("err = %v, want the browser login error", err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("dtwiz config dir was created (stat err = %v)", err)
	}
}

func TestLogin_URLWithPath_StoresEnvironmentOrigin(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"app URL from the browser", "https://abc12345.apps.dynatrace.com/ui/apps/dynatrace.upgrade.assistant/"},
		{"query", "https://abc12345.apps.dynatrace.com/?tab=1"},
		{"trailing slash", "https://abc12345.apps.dynatrace.com/"},
		{"no scheme", "abc12345.apps.dynatrace.com"},
		{"origin", testEnv},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := isolate(t)
			auth := &fakeAuth{}

			// Act
			s, err := auth.client().Login(context.Background(), tt.input)

			// Assert
			if err != nil {
				t.Fatalf("Login: %v", err)
			}
			if s.Environment != testEnv {
				t.Errorf("Environment = %q, want %q", s.Environment, testEnv)
			}
			if got := auth.lastCfg.EnvironmentURL; got != testEnv {
				t.Errorf("login resource = %q, want %q", got, testEnv)
			}
			if got := readIndex(t, dir)[0]["environment"]; got != testEnv {
				t.Errorf("stored environment = %v, want %q", got, testEnv)
			}
		})
	}
}

func TestLogin_Again_KeepsServiceUserAndToken(t *testing.T) {
	// Arrange
	dir := isolate(t)
	auth := &fakeAuth{}
	iam := &fakeIAM{}
	client := provisionClient(t, auth, iam)
	if _, err := client.PlatformToken(context.Background(), testEnv); err != nil {
		t.Fatalf("PlatformToken: %v", err)
	}
	auth.refreshErr = errors.New("invalid_grant")

	// Act
	_, err := client.Login(context.Background(), testEnv)

	// Assert
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if auth.calls != 2 {
		t.Fatalf("browser logins = %d, want 2", auth.calls)
	}
	s := readIndex(t, dir)[0]
	if s["service_user"] != fakeUser || s["token_version"] != float64(TokenScopesVersion) {
		t.Errorf("new login dropped the service user or token: %v, %v", s["service_user"], s["token_version"])
	}
}

func TestLogin_StorageChanged_MovesSessionAndDropsOldToken(t *testing.T) {
	// Arrange
	dir := isolate(t)
	auth := &fakeAuth{}
	client := provisionClient(t, auth, &fakeIAM{})
	if _, err := client.PlatformToken(context.Background(), testEnv); err != nil {
		t.Fatalf("PlatformToken: %v", err)
	}
	auth.refreshErr = errors.New("invalid_grant")
	t.Setenv(EnvTokenStorage, "file")

	// Act
	_, err := client.Login(context.Background(), testEnv)

	// Assert
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if _, ok := storedRefreshToken(t, testHost); ok {
		t.Error("refresh token still in the keyring")
	}
	if _, err := keyring.Get("dtwiz", testHost+".platform-token"); err == nil {
		t.Error("platform token still in the keyring")
	}
	if _, err := os.Stat(filepath.Join(dir, "tokens", testHost)); err != nil {
		t.Errorf("refresh token file: %v", err)
	}
	s := readIndex(t, dir)[0]
	if s["storage"] != "file" || s["service_user"] != fakeUser {
		t.Errorf("storage %v, service user %v; want file and %s", s["storage"], s["service_user"], fakeUser)
	}
	if v, ok := s["token_version"]; ok && v != float64(0) {
		t.Errorf("token_version = %v, want none so the next command creates a token in the file", v)
	}
}
