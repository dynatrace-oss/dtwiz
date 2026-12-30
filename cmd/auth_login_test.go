package cmd

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Dynatrace/dtctl/sdk/session"

	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/oauth"
)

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

// assertLoggedIn fails unless dtwiz has exactly one session, for environment.
func assertLoggedIn(t *testing.T, environment string) {
	t.Helper()
	sessions, err := oauth.ListSessions()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(sessions) != 1 || sessions[0].Environment != environment {
		t.Errorf("sessions = %+v, want one for %s", sessions, environment)
	}
}

func TestAuthLoginCmd_CreatesPlatformToken(t *testing.T) {
	// Arrange
	featureflags.SetCLIOverrideForTest(t, featureflags.OAuthLogin, true)
	isolateAuth(t)
	stubOAuthLogin(t)
	setEnvironmentFlag(t, "https://abc12345.apps.dynatrace.com")
	authLoginCmd.SetContext(context.Background())
	var err error

	// Act
	out := captureAuthOutput(t, func() { err = authLoginCmd.RunE(authLoginCmd, nil) })

	// Assert
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if !strings.Contains(out, "Created dtwiz's platform token for service user dtwiz-service-user.") {
		t.Errorf("output does not report the new token:\n%s", out)
	}
	if strings.Contains(out, "dt0s16.TEST") {
		t.Error("output contains the token")
	}
}

func TestAuthLoginCmd_ProvisioningForbidden_NamesPermissions(t *testing.T) {
	// Arrange
	featureflags.SetCLIOverrideForTest(t, featureflags.OAuthLogin, true)
	isolateAuth(t)
	stubOAuthLoginIAM(t, true)
	setEnvironmentFlag(t, "https://abc12345.apps.dynatrace.com")
	authLoginCmd.SetContext(context.Background())
	var err error

	// Act
	out := captureAuthOutput(t, func() { err = authLoginCmd.RunE(authLoginCmd, nil) })

	// Assert
	if !errors.Is(err, oauth.ErrProvisioningNotAllowed) {
		t.Fatalf("err = %v, want ErrProvisioningNotAllowed", err)
	}
	if !errors.Is(err, installer.ErrAlreadyReported) {
		t.Errorf("err = %v, want ErrAlreadyReported so Execute doesn't repeat the warning", err)
	}
	for _, want := range append(oauth.ProvisioningPermissions, "--platform-token") {
		if !strings.Contains(out, want) {
			t.Errorf("output does not mention %s:\n%s", want, out)
		}
	}
}
