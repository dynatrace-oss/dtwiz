package cmd

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dynatrace-oss/dtwiz/pkg/display"
	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/logger"
	"github.com/dynatrace-oss/dtwiz/pkg/oauth"
)

// provisionTimeout bounds creating dtwiz's platform token when a command needs it.
const provisionTimeout = time.Minute

// minReplaceAge is how old dtwiz's platform token must be before dtwiz replaces
// it for being rejected. A probe that is rejected for a healthy token, say
// through a tenant policy, would otherwise create a new token on every command.
const minReplaceAge = 5 * time.Minute

// now returns the current time. A variable so tests can move the clock.
var now = time.Now

// loginEnvironment returns the environment for dtwiz's own platform token:
// --environment or DT_ENVIRONMENT, else dtctl's current context when dtwiz is
// logged in to it. It returns "" when dtwiz isn't logged in to that environment.
func loginEnvironment() string {
	envURL := environmentHint()
	fromDtctl := envURL == ""
	if fromDtctl {
		envURL = oauth.DtctlEnvironment()
	}
	if envURL == "" || !oauth.HasSession(installer.AppsURL(envURL)) {
		return ""
	}
	if fromDtctl {
		logger.Verbose("using the environment of dtctl's current context", "environment", envURL)
	}
	return envURL
}

// loginPlatformToken returns dtwiz's platform token from dtwiz auth login, the
// last credential source after --platform-token and DT_PLATFORM_TOKEN. It
// creates the token when none is stored or its scope list is out of date. With
// the oauth-login flag off, or without a session, it returns "" and reads no
// session data beyond the flag check.
func loginPlatformToken() (envURL, token string, err error) {
	if !featureflags.IsEnabled(featureflags.OAuthLogin) {
		return "", "", nil
	}
	envURL = loginEnvironment()
	if envURL == "" {
		return "", "", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), provisionTimeout)
	defer cancel()
	client, appsURL := newOAuthLoginClient(), installer.AppsURL(envURL)
	t, err := platformTokenFromLogin(ctx, client, appsURL)
	if err != nil {
		return "", "", err
	}
	var probeErr error
	if !t.Created {
		if probeErr = checkLoginToken(envURL, t.Token); probeErr == nil {
			acceptedProbe = probeKey{envURL, t.Token}
		}
	}
	if tokenRejected(probeErr) {
		if age := now().Sub(t.CreatedAt); age < minReplaceAge {
			logger.Verbose("the tenant rejected dtwiz's platform token, but it is only minutes old, keeping it", "age", age.Round(time.Second))
			display.PrintlnColored(display.ColorWarning, "⚠ The tenant rejected dtwiz's platform token. If you just deleted it, retry in a few minutes.")
		} else {
			// The token no longer works, for example because an admin
			// deleted its service user. dtwiz creates a new one rather than
			// failing until the next login.
			logger.Verbose("replacing dtwiz's platform token", "service_user", t.ServiceUser)
			display.Println("The tenant rejected dtwiz's platform token, creating a new one…")
			if err := oauth.DiscardPlatformToken(appsURL); err != nil {
				return "", "", err
			}
			if t, err = platformTokenFromLogin(ctx, client, appsURL); err != nil {
				return "", "", err
			}
		}
	}
	if t.Created {
		logger.Verbose("created dtwiz's platform token", "service_user", t.ServiceUser)
		waitCtx, cancelWait := context.WithTimeout(context.Background(), tokenWaitTimeout)
		defer cancelWait()
		waitUntilAccepted(waitCtx, envURL, t.Token)
	}
	return envURL, t.Token, nil
}

// tokenWaitInterval is how often waitUntilAccepted checks a new token. A
// variable so tests can shorten it.
var tokenWaitInterval = 2 * time.Second

// tokenWaitTimeout bounds waitUntilAccepted, separately from provisionTimeout
// so a slow token creation doesn't shorten the wait.
const tokenWaitTimeout = 30 * time.Second

// waitUntilAccepted waits until the tenant accepts a token dtwiz just created:
// for a few seconds after creation it rejects it with 403. It gives up when
// ctx ends and leaves any error to the command's own credential check.
func waitUntilAccepted(ctx context.Context, envURL, token string) {
	if !tokenRejected(checkLoginToken(envURL, token)) {
		return
	}
	display.Println("Waiting for the tenant to accept the new platform token…")
	for {
		select {
		case <-ctx.Done():
			logger.Warn(fmt.Sprintf("the tenant did not accept the new platform token within %s", tokenWaitTimeout))
			return
		case <-time.After(tokenWaitInterval):
		}
		if !tokenRejected(checkLoginToken(envURL, token)) {
			return
		}
	}
}

// checkLoginToken checks dtwiz's stored platform token against the tenant
// before a command uses it. A variable so tests can replace it.
var checkLoginToken = checkPlatformToken

// tokenRejected reports whether err from checkPlatformToken means the tenant
// rejected dtwiz's token, not that it was unreachable. A deleted token gets
// 403, not 401, so both count. dtwiz controls this token's scopes and policy,
// so a 403 means it was deleted or its policy was unbound, and creating a new
// token fixes both.
func tokenRejected(err error) bool {
	var authErr *installer.AuthError
	if !errors.As(err, &authErr) {
		return false
	}
	return authErr.Reason == "authentication_failed" || authErr.Reason == "invalid_token"
}

// platformTokenFromLogin returns dtwiz's platform token for environment,
// creating it if needed, with the errors commands show.
func platformTokenFromLogin(ctx context.Context, client *oauth.Client, environment string) (*oauth.PlatformToken, error) {
	t, err := client.PlatformToken(ctx, environment)
	if errors.Is(err, oauth.ErrProvisioningNotAllowed) {
		return nil, fmt.Errorf("%s\n%s: %w", provisioningNotAllowed(), provisioningNotAllowedHint, err)
	}
	if err != nil {
		return nil, fmt.Errorf("get dtwiz's platform token: %w", err)
	}
	return t, nil
}

// provisioningNotAllowed says which permissions dtwiz's token needs.
func provisioningNotAllowed() string {
	return fmt.Sprintf("dtwiz can't create its platform token: your user needs the %s permissions.",
		strings.Join(oauth.ProvisioningPermissions, ", "))
}

const provisioningNotAllowedHint = "Ask an admin for them, or create a token in the QuickStart app and pass it with --platform-token or DT_PLATFORM_TOKEN."

// statusCredential returns the environment and platform token dtwiz status
// checks, and the credential source it names. With the oauth-login flag on, it
// also reads dtwiz's stored token, but never creates one. source is "" when no
// credential is configured, and always with the flag off.
func statusCredential() (envURL, token, source string) {
	envURL, token = environmentHint(), platformToken()
	switch {
	case !featureflags.IsEnabled(featureflags.OAuthLogin):
		return envURL, token, ""
	case platformTokenFlag != "":
		return envURL, token, "--platform-token"
	case token != "":
		return envURL, token, "DT_PLATFORM_TOKEN"
	}
	loginEnv := loginEnvironment()
	if loginEnv == "" {
		return envURL, "", ""
	}
	t, err := oauth.StoredPlatformToken(installer.AppsURL(loginEnv))
	if errors.Is(err, oauth.ErrNoSession) {
		return loginEnv, "", "dtwiz login (no platform token yet; the next command creates one)"
	}
	if err != nil {
		return loginEnv, "", fmt.Sprintf("dtwiz login (can't read the stored platform token: %v)", err)
	}
	return loginEnv, t.Token, fmt.Sprintf("dtwiz login (service user %s, the token doesn't expire)", serviceUserLabel(t.ServiceUserName, t.ServiceUser))
}

// serviceUserLabel names a service user the way Identity & access management
// lists it, falling back to the UUID for service users created before dtwiz
// stored names.
func serviceUserLabel(name, uuid string) string {
	if name != "" {
		return name
	}
	return uuid
}
