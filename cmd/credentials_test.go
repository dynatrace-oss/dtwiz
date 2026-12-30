package cmd

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Dynatrace/dtctl/sdk/session"

	"github.com/dynatrace-oss/dtwiz/pkg/analyzer"
	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/oauth"
)

const (
	testEnv          = "https://abc12345.apps.dynatrace.com"
	testDtwizToken   = "dt0s16.TEST.secret"
	testEnvVarToken  = "dt0s16.ENV.secret"
	testFlagToken    = "dt0s16.FLAG.secret"
	errNoPlatformTok = "no Dynatrace platform token configured"
)

// logInForTest runs dtwiz auth login for environment against the stubbed
// browser login and IAM API, and returns its error.
func logInForTest(t *testing.T, environment string) error {
	t.Helper()
	setEnvironmentFlag(t, environment)
	authLoginCmd.SetContext(context.Background())
	var err error
	captureAuthOutput(t, func() { err = authLoginCmd.RunE(authLoginCmd, nil) })
	return err
}

// clearPlatformToken unsets --platform-token and DT_PLATFORM_TOKEN.
func clearPlatformToken(t *testing.T) {
	t.Helper()
	orig := platformTokenFlag
	platformTokenFlag = ""
	t.Cleanup(func() { platformTokenFlag = orig })
	t.Setenv("DT_PLATFORM_TOKEN", "")
}

// setDtctlContext writes a dtctl config whose current context points at environment.
func setDtctlContext(t *testing.T, environment string) {
	t.Helper()
	cfg := session.NewConfig()
	cfg.SetContext("prod", environment, "prod-oauth")
	cfg.CurrentContext = "prod"
	if err := cfg.SaveTo(session.DefaultConfigPath()); err != nil {
		t.Fatalf("write dtctl config: %v", err)
	}
}

// loggedIn sets up a dtwiz login with a stored platform token for testEnv.
func loggedIn(t *testing.T) {
	t.Helper()
	featureflags.SetCLIOverrideForTest(t, featureflags.OAuthLogin, true)
	isolateAuth(t)
	stubOAuthLogin(t)
	if err := logInForTest(t, testEnv); err != nil {
		t.Fatalf("login: %v", err)
	}
	clearPlatformToken(t)
	resetAcceptedProbe(t)
}

func TestGetDtEnvironment_LoggedIn_UsesDtwizToken(t *testing.T) {
	// Arrange
	loggedIn(t)

	// Act
	envURL, _, platformTok, err := getDtEnvironment()

	// Assert
	if err != nil {
		t.Fatalf("getDtEnvironment: %v", err)
	}
	if envURL != testEnv || platformTok != testDtwizToken {
		t.Errorf("got (%q, %q), want (%q, the dtwiz token)", envURL, platformTok, testEnv)
	}
}

func TestGetDtEnvironment_EnvVarWinsOverLogin(t *testing.T) {
	// Arrange
	loggedIn(t)
	t.Setenv("DT_PLATFORM_TOKEN", testEnvVarToken)

	// Act
	_, _, platformTok, err := getDtEnvironment()

	// Assert
	if err != nil {
		t.Fatalf("getDtEnvironment: %v", err)
	}
	if platformTok != testEnvVarToken {
		t.Error("the dtwiz token was used instead of DT_PLATFORM_TOKEN")
	}
}

func TestGetDtEnvironment_FlagOff_IgnoresLogin(t *testing.T) {
	// Arrange
	loggedIn(t)
	featureflags.SetCLIOverrideForTest(t, featureflags.OAuthLogin, false)
	newOAuthLoginClient = func() *oauth.Client {
		t.Fatal("the OAuth client was created with the flag off")
		return nil
	}

	// Act
	_, _, _, err := getDtEnvironment()

	// Assert
	if err == nil || !strings.Contains(err.Error(), errNoPlatformTok) {
		t.Fatalf("err = %v, want %q", err, errNoPlatformTok)
	}
	if strings.Contains(err.Error(), "dtwiz auth login") {
		t.Error("the error suggests dtwiz auth login with the flag off")
	}
}

func TestGetDtEnvironment_NoEnvironment_UsesDtctlContext(t *testing.T) {
	// Arrange
	loggedIn(t)
	setDtctlContext(t, testEnv)
	setEnvironmentFlag(t, "")

	// Act
	envURL, _, platformTok, err := getDtEnvironment()

	// Assert
	if err != nil {
		t.Fatalf("getDtEnvironment: %v", err)
	}
	if envURL != testEnv || platformTok != testDtwizToken {
		t.Errorf("got (%q, %q), want dtctl's environment and the dtwiz token", envURL, platformTok)
	}
}

func TestGetDtEnvironment_DtctlContextWithoutLogin_NotUsed(t *testing.T) {
	// Arrange
	loggedIn(t)
	setDtctlContext(t, "https://other123.apps.dynatrace.com")
	setEnvironmentFlag(t, "")

	// Act
	_, _, _, err := getDtEnvironment()

	// Assert
	if err == nil || !strings.Contains(err.Error(), "no Dynatrace environment URL configured") {
		t.Errorf("err = %v, want the missing-environment error", err)
	}
}

func TestGetDtEnvironment_NotLoggedIn_SuggestsLogin(t *testing.T) {
	// Arrange
	featureflags.SetCLIOverrideForTest(t, featureflags.OAuthLogin, true)
	isolateAuth(t)
	stubOAuthLogin(t)
	setEnvironmentFlag(t, testEnv)
	clearPlatformToken(t)

	// Act
	_, _, _, err := getDtEnvironment()

	// Assert
	if err == nil || !strings.Contains(err.Error(), errNoPlatformTok) || !strings.Contains(err.Error(), "dtwiz auth login") {
		t.Errorf("err = %v, want %q with a dtwiz auth login hint", err, errNoPlatformTok)
	}
}

func TestGetDtEnvironment_ProvisioningForbidden_NamesPermissions(t *testing.T) {
	// Arrange
	featureflags.SetCLIOverrideForTest(t, featureflags.OAuthLogin, true)
	isolateAuth(t)
	stubOAuthLoginIAM(t, true)
	if err := logInForTest(t, testEnv); !errors.Is(err, oauth.ErrProvisioningNotAllowed) {
		t.Fatalf("login: %v, want ErrProvisioningNotAllowed", err)
	}
	clearPlatformToken(t)

	// Act
	_, _, _, err := getDtEnvironment()

	// Assert
	if !errors.Is(err, oauth.ErrProvisioningNotAllowed) {
		t.Fatalf("err = %v, want ErrProvisioningNotAllowed", err)
	}
	for _, want := range append(oauth.ProvisioningPermissions, "--platform-token") {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %s: %v", want, err)
		}
	}
}

// ageTokens moves the clock past minReplaceAge, so a token created by the
// test counts as old.
func ageTokens(t *testing.T) {
	t.Helper()
	orig := now
	now = func() time.Time { return time.Now().Add(2 * minReplaceAge) }
	t.Cleanup(func() { now = orig })
}

func TestGetDtEnvironment_RecentTokenRejected_KeepsToken(t *testing.T) {
	// Arrange
	loggedIn(t)
	setEnvironmentFlag(t, testEnv)
	stubCheckLoginToken(t, func(string, string) error {
		return fmt.Errorf("platform token: rejected: %w", &installer.AuthError{Reason: "invalid_token"})
	})

	var tok string
	var err error

	// Act
	out := captureAuthOutput(t, func() { _, _, tok, err = getDtEnvironment() })

	// Assert
	if err != nil {
		t.Fatalf("getDtEnvironment: %v", err)
	}
	if tok != testDtwizToken {
		t.Errorf("token = %q, want the recent token %q kept", tok, testDtwizToken)
	}
	if stored, err := oauth.StoredPlatformToken(testEnv); err != nil || stored.Token != testDtwizToken {
		t.Errorf("stored token changed: %v (err %v)", stored, err)
	}
	if !strings.Contains(out, "The tenant rejected dtwiz's platform token") {
		t.Errorf("output does not warn that the token was rejected:\n%s", out)
	}
}

// resetAcceptedProbe clears the remembered probe around a test.
func resetAcceptedProbe(t *testing.T) {
	t.Helper()
	acceptedProbe = probeKey{}
	t.Cleanup(func() { acceptedProbe = probeKey{} })
}

func TestGetDtEnvironment_StoredTokenAccepted_NotProbedAgain(t *testing.T) {
	// Arrange
	loggedIn(t)
	setEnvironmentFlag(t, testEnv)
	stubCheckLoginToken(t, func(string, string) error { return nil })
	probes := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { probes++ }))
	defer srv.Close()

	// Act
	_, _, tok, err := getDtEnvironment()
	if err != nil {
		t.Fatalf("getDtEnvironment: %v", err)
	}
	if acceptedProbe != (probeKey{testEnv, tok}) {
		t.Fatalf("remembered %+v, want the accepted stored token", acceptedProbe)
	}
	acceptedProbe = probeKey{srv.URL, tok} // the test tenant stands in for testEnv
	errAccepted := checkPlatformToken(srv.URL, tok)
	errOther := checkPlatformToken(srv.URL, tok+"-other")

	// Assert
	if errAccepted != nil || probes != 1 {
		t.Errorf("got %d probes (err %v), want one, for the other token only", probes, errAccepted)
	}
	if errOther != nil {
		t.Errorf("probe of the other token failed: %v", errOther)
	}
}

func TestGetDtEnvironment_NewToken_NotRemembered(t *testing.T) {
	// Arrange
	loggedIn(t)
	ageTokens(t)
	setEnvironmentFlag(t, testEnv)
	stubCheckLoginToken(t, func(_, token string) error {
		if token == testDtwizToken {
			return fmt.Errorf("platform token: rejected: %w", &installer.AuthError{Reason: "invalid_token"})
		}
		return nil
	})

	// Act
	_, _, tok, err := getDtEnvironment()

	// Assert
	if err != nil {
		t.Fatalf("getDtEnvironment: %v", err)
	}
	if tok != testDtwizToken+"-2" {
		t.Fatalf("token = %q, want the new token", tok)
	}
	if acceptedProbe != (probeKey{}) {
		t.Error("the new token was remembered as probed, so the command would not check it")
	}
}

func TestGetDtEnvironment_StoredTokenRejected_CreatesNewToken(t *testing.T) {
	// A deleted token gets 403 (invalid_token); a 401 counts too.
	for _, reason := range []string{"invalid_token", "authentication_failed"} {
		t.Run(reason, func(t *testing.T) {
			// Arrange
			loggedIn(t)
			ageTokens(t)
			setEnvironmentFlag(t, testEnv)
			var checked []string
			stubCheckLoginToken(t, func(_, token string) error {
				checked = append(checked, token)
				if token != testDtwizToken {
					return nil
				}
				return fmt.Errorf("platform token: rejected: %w", &installer.AuthError{Reason: reason})
			})

			var tok string
			var err error

			// Act
			out := captureAuthOutput(t, func() { _, _, tok, err = getDtEnvironment() })

			// Assert
			if err != nil {
				t.Fatalf("getDtEnvironment: %v", err)
			}
			want := testDtwizToken + "-2"
			if tok != want {
				t.Errorf("token = %q, want the new token %q", tok, want)
			}
			if len(checked) != 2 || checked[0] != testDtwizToken || checked[1] != want {
				t.Errorf("checked %v, want the stored token, then the new one", checked)
			}
			stored, err := oauth.StoredPlatformToken(testEnv)
			if err != nil || stored.Token != want {
				t.Errorf("stored token = %v (err %v), want %q", stored, err, want)
			}
			if !strings.Contains(out, "creating a new one") {
				t.Errorf("output does not say a new token is created:\n%s", out)
			}
		})
	}
}

func TestGetDtEnvironment_NewTokenNotYetAccepted_Waits(t *testing.T) {
	// Arrange
	loggedIn(t)
	ageTokens(t)
	setEnvironmentFlag(t, testEnv)
	want := testDtwizToken + "-2"
	newTokenChecks := 0
	stubCheckLoginToken(t, func(_, token string) error {
		if token == want {
			newTokenChecks++
			if newTokenChecks > 2 {
				return nil
			}
		}
		return fmt.Errorf("platform token: rejected: %w", &installer.AuthError{Reason: "invalid_token"})
	})

	// Act
	var tok string
	var err error
	out := captureAuthOutput(t, func() { _, _, tok, err = getDtEnvironment() })

	// Assert
	if err != nil {
		t.Fatalf("getDtEnvironment: %v", err)
	}
	if tok != want {
		t.Errorf("token = %q, want %q", tok, want)
	}
	if newTokenChecks != 3 {
		t.Errorf("new token checked %d times, want 3 (rejected twice, then accepted)", newTokenChecks)
	}
	if strings.Count(out, "Waiting for the tenant to accept the new platform token") != 1 {
		t.Errorf("output = %q, want the waiting line once", out)
	}
}

func TestWaitUntilAccepted_NeverAccepted_ReturnsWhenContextEnds(t *testing.T) {
	// Arrange
	checks := 0
	stubCheckLoginToken(t, func(string, string) error {
		checks++
		return fmt.Errorf("platform token: rejected: %w", &installer.AuthError{Reason: "invalid_token"})
	})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	done := make(chan struct{})

	// Act
	go func() {
		captureAuthOutput(t, func() { waitUntilAccepted(ctx, testEnv, testDtwizToken) })
		close(done)
	}()

	// Assert
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("waitUntilAccepted did not return after its context ended")
	}
	if checks < 2 {
		t.Errorf("token checked %d times, want more than once", checks)
	}
}

func TestGetDtEnvironment_StoredTokenCheckFails_KeepsToken(t *testing.T) {
	// Arrange
	loggedIn(t)
	setEnvironmentFlag(t, testEnv)
	stubCheckLoginToken(t, func(string, string) error {
		return fmt.Errorf("platform token: environment not reachable: %w", &installer.NetworkError{Reason: "environment_not_reachable"})
	})

	// Act
	_, _, tok, err := getDtEnvironment()

	// Assert
	if err != nil {
		t.Fatalf("getDtEnvironment: %v", err)
	}
	if tok != testDtwizToken {
		t.Errorf("token = %q, want the stored token %q", tok, testDtwizToken)
	}
	if stored, err := oauth.StoredPlatformToken(testEnv); err != nil || stored.Token != testDtwizToken {
		t.Errorf("stored token changed: %v (err %v)", stored, err)
	}
}

func TestStatusCredential_Sources(t *testing.T) {
	tests := []struct {
		name       string
		flagToken  string
		envToken   string
		wantToken  string
		wantSource string
	}{
		{"flag", testFlagToken, testEnvVarToken, testFlagToken, "--platform-token"},
		{"env var", "", testEnvVarToken, testEnvVarToken, "DT_PLATFORM_TOKEN"},
		{"login", "", "", testDtwizToken, "dtwiz login (service user dtwiz-service-user, the token doesn't expire)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			loggedIn(t)
			platformTokenFlag = tt.flagToken
			t.Setenv("DT_PLATFORM_TOKEN", tt.envToken)

			// Act
			envURL, token, source := statusCredential()

			// Assert
			if envURL != testEnv || token != tt.wantToken || source != tt.wantSource {
				t.Errorf("got (%q, %q, %q), want (%q, %q, %q)", envURL, token, source, testEnv, tt.wantToken, tt.wantSource)
			}
			if strings.Contains(source, "dt0s16") {
				t.Error("the source contains a token")
			}
		})
	}
}

func TestStatusCredential_LoggedInWithoutToken_CreatesNothing(t *testing.T) {
	// Arrange
	featureflags.SetCLIOverrideForTest(t, featureflags.OAuthLogin, true)
	isolateAuth(t)
	stubOAuthLoginIAM(t, true)
	_ = logInForTest(t, testEnv)
	clearPlatformToken(t)
	newOAuthLoginClient = func() *oauth.Client {
		t.Fatal("status created an OAuth client")
		return nil
	}

	// Act
	_, token, source := statusCredential()

	// Assert
	if token != "" || !strings.Contains(source, "no platform token yet") {
		t.Errorf("got (%q, %q), want no token and a note that none exists yet", token, source)
	}
}

func TestStatusCredential_StoredTokenUnreadable_ShowsError(t *testing.T) {
	// Arrange
	loggedIn(t)
	var tokenFile string
	_ = filepath.WalkDir(os.Getenv("HOME"), func(path string, d fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(path, ".platform-token") {
			tokenFile = path
		}
		return nil
	})
	if tokenFile == "" {
		t.Fatal("no stored platform token file")
	}
	// A directory in place of the file makes reading it fail with an error
	// other than "not found".
	if err := os.Remove(tokenFile); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(tokenFile, 0o700); err != nil {
		t.Fatal(err)
	}

	// Act
	_, token, source := statusCredential()

	// Assert
	if token != "" || !strings.Contains(source, "can't read the stored platform token") {
		t.Errorf("got (%q, %q), want no token and the read error", token, source)
	}
}

func TestCheckCloudConnections_LoggedInWithoutToken_CreatesNothing(t *testing.T) {
	// Arrange
	featureflags.SetCLIOverrideForTest(t, featureflags.OAuthLogin, true)
	isolateAuth(t)
	stubOAuthLoginIAM(t, true)
	_ = logInForTest(t, testEnv)
	clearPlatformToken(t)
	newOAuthLoginClient = func() *oauth.Client {
		t.Fatal("the cloud connection check created an OAuth client")
		return nil
	}
	info := &analyzer.SystemInfo{
		Azure: &analyzer.AzureInfo{Available: true},
		GCP:   &analyzer.GCPInfo{Available: true},
	}

	// Act
	checkCloudConnections(info)

	// Assert
	if info.AzureConfigured || info.GCPConfigured {
		t.Errorf("got Azure %v, GCP %v, want both unchecked", info.AzureConfigured, info.GCPConfigured)
	}
}

func TestStatusCredential_FlagOff_IgnoresLogin(t *testing.T) {
	// Arrange
	loggedIn(t)
	featureflags.SetCLIOverrideForTest(t, featureflags.OAuthLogin, false)

	// Act
	_, token, source := statusCredential()

	// Assert
	if token != "" || source != "" {
		t.Errorf("got (%q, %q), want no token and no source", token, source)
	}
}

func TestStatusCredential_NothingConfigured_NoSource(t *testing.T) {
	// Arrange
	featureflags.SetCLIOverrideForTest(t, featureflags.OAuthLogin, true)
	isolateAuth(t)
	setEnvironmentFlag(t, testEnv)
	clearPlatformToken(t)

	// Act
	_, token, source := statusCredential()

	// Assert
	if token != "" || source != "" {
		t.Errorf("got (%q, %q), want nothing", token, source)
	}
}

func TestServiceUserLabel(t *testing.T) {
	tests := []struct {
		name, serviceUser, uuid, want string
	}{
		{"name stored", "dtwiz-service-user (a@b.c)", "1234", "dtwiz-service-user (a@b.c)"},
		{"created before names were stored", "", "1234", "1234"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := serviceUserLabel(tt.serviceUser, tt.uuid)

			// Assert
			if got != tt.want {
				t.Errorf("serviceUserLabel = %q, want %q", got, tt.want)
			}
		})
	}
}
