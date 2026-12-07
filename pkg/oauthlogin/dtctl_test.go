package oauthlogin_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dynatrace-oss/dtctl/sdk/session"

	"github.com/dynatrace-oss/dtwiz/pkg/oauthlogin"
)

func TestDtctlEnvironment_NoConfig_ReturnsEmpty(t *testing.T) {
	// Arrange
	isolate(t)

	// Act
	env := oauthlogin.DtctlEnvironment()

	// Assert
	if env != "" {
		t.Errorf("env = %q, want empty", env)
	}
}

func TestDtctlEnvironment_CurrentContext_ReturnsItsEnvironment(t *testing.T) {
	// Arrange
	isolate(t)
	writeDtctlContext(t, testEnv+"/")

	// Act
	env := oauthlogin.DtctlEnvironment()

	// Assert
	if env != testEnv {
		t.Errorf("env = %q, want %q", env, testEnv)
	}
}

func TestDtctlEnvironment_HonorsDtctlConfigEnvVar(t *testing.T) {
	// Arrange
	isolate(t)
	path := filepath.Join(t.TempDir(), "custom.yaml")
	cfg := session.NewConfig()
	cfg.SetContext("other", otherEnv, "")
	cfg.CurrentContext = "other"
	if err := cfg.SaveTo(path); err != nil {
		t.Fatalf("write config: %v", err)
	}
	t.Setenv(session.EnvConfig, path)

	// Act
	env := oauthlogin.DtctlEnvironment()

	// Assert
	if env != otherEnv {
		t.Errorf("env = %q, want %q", env, otherEnv)
	}
}

func TestDtctlEnvironment_DoesNotModifyDtctlConfig(t *testing.T) {
	// Arrange
	isolate(t)
	writeDtctlContext(t, testEnv)
	path := session.DefaultConfigPath()
	before, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	time.Sleep(10 * time.Millisecond)

	// Act
	_ = oauthlogin.DtctlEnvironment()

	// Assert
	after, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if !after.ModTime().Equal(before.ModTime()) {
		t.Error("dtctl config was modified")
	}
}
