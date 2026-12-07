package oauthlogin

import (
	"os"

	"github.com/dynatrace-oss/dtctl/sdk/session"
)

// EnvClientID overrides dtwiz's OAuth client ID. It is meant for testing a
// client registration before dtwiz ships with it.
const EnvClientID = "DTWIZ_OAUTH_CLIENT_ID"

// clientIDs are dtwiz's OAuth clients, one per SSO stage.
var clientIDs = map[session.Environment]string{
	session.EnvironmentProd: "dt0s12.dtwiz-prod",
	session.EnvironmentDev:  "dt0s12.dtwiz-dev",
	session.EnvironmentHard: "dt0s12.dtwiz-sprint",
}

// oauthConfig returns the OAuth settings for environment: the SDK's SSO
// endpoints for the environment's stage, with dtwiz's client and scopes.
func oauthConfig(environment string, scopes []string) *session.OAuthConfig {
	cfg := session.OAuthConfigFromEnvironmentURL(environment, session.DefaultSafetyLevel, scopes)
	cfg.ClientID = clientIDs[cfg.Environment]
	if id := os.Getenv(EnvClientID); id != "" {
		cfg.ClientID = id
	}
	return cfg
}
