package cmd

import (
	"context"
	"strings"
	"testing"

	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
	"github.com/dynatrace-oss/dtwiz/pkg/oauth"
)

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
	if sessions, _ := oauth.ListSessions(); len(sessions) != 0 {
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

func TestAuthLogoutCmd_ProvisionedToken_NamesServiceUser(t *testing.T) {
	// Arrange
	featureflags.SetCLIOverrideForTest(t, featureflags.OAuthLogin, true)
	isolateAuth(t)
	stubOAuthLogin(t)
	setEnvironmentFlag(t, "https://abc12345.apps.dynatrace.com")
	authLoginCmd.SetContext(context.Background())
	if err := authLoginCmd.RunE(authLoginCmd, nil); err != nil {
		t.Fatalf("login: %v", err)
	}
	var err error

	// Act
	out := captureAuthOutput(t, func() { err = authLogoutCmd.RunE(authLogoutCmd, nil) })

	// Assert
	if err != nil {
		t.Fatalf("logout: %v", err)
	}
	if !strings.Contains(out, "delete the platform tokens of service user dtwiz-service-user in") {
		t.Errorf("logout does not say how to revoke the token:\n%s", out)
	}
}
