package cmd

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/logger"
	"github.com/dynatrace-oss/dtwiz/pkg/oauth"
)

// provisionTimeout bounds creating dtwiz's platform token when a command needs it.
const provisionTimeout = time.Minute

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
	t, err := newOAuthLoginClient().PlatformToken(ctx, installer.AppsURL(envURL))
	if errors.Is(err, oauth.ErrProvisioningNotAllowed) {
		return "", "", fmt.Errorf("%s\n%s: %w", provisioningNotAllowed(), provisioningNotAllowedHint, err)
	}
	if err != nil {
		return "", "", fmt.Errorf("get dtwiz's platform token: %w", err)
	}
	if t.Created {
		logger.Verbose("created dtwiz's platform token", "service_user", t.ServiceUser)
	}
	return envURL, t.Token, nil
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
