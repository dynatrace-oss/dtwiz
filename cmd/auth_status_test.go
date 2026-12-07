package cmd

import (
	"testing"

	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
)

func TestAuthStatusCmd_NotLoggedIn_Succeeds(t *testing.T) {
	// Arrange
	featureflags.SetCLIOverrideForTest(t, featureflags.OAuthLogin, true)
	isolateAuth(t)

	// Act
	err := authStatusCmd.RunE(authStatusCmd, nil)

	// Assert
	if err != nil {
		t.Errorf("status: %v, want nil", err)
	}
}
