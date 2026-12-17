package cmd

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInstallAzureCmd_RunE_ValidatesPlatformToken(t *testing.T) {
	origEnvironmentFlag := environmentFlag
	origPlatformTokenFlag := platformTokenFlag
	origAccessTokenFlag := accessTokenFlag
	t.Cleanup(func() {
		environmentFlag = origEnvironmentFlag
		platformTokenFlag = origPlatformTokenFlag
		accessTokenFlag = origAccessTokenFlag
	})

	validationCalled := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		validationCalled = true
		if r.URL.Path != "/platform/storage/query/v1/query:verify" {
			t.Fatalf("unexpected request path: %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer dt0s16.platform" {
			t.Fatalf("Authorization header = %q, want platform bearer token", got)
		}
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	environmentFlag = srv.URL
	platformTokenFlag = "dt0s16.platform"
	accessTokenFlag = "dt0c01.access"

	err := installAzureCmd.RunE(installAzureCmd, nil)
	if err == nil {
		t.Fatal("expected platform token validation error, got nil")
	}
	if !validationCalled {
		t.Fatal("expected Azure install command to validate the platform token")
	}
}
