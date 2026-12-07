package oauthlogin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/dynatrace-oss/dtctl/sdk/session"
	"github.com/dynatrace-oss/dtctl/sdk/urls"

	"github.com/dynatrace-oss/dtwiz/pkg/logger"
)

// Authenticator runs the interactive part of the login and returns the tokens.
type Authenticator func(ctx context.Context, cfg *session.OAuthConfig) (*session.TokenSet, error)

// browserLogin runs the SDK's authorization-code flow with PKCE in the browser.
func browserLogin(ctx context.Context, cfg *session.OAuthConfig) (*session.TokenSet, error) {
	flow, err := session.NewOAuthFlow(cfg)
	if err != nil {
		return nil, err
	}
	return flow.Start(ctx)
}

// Refresher exchanges a refresh token for new tokens at SSO's token endpoint.
type Refresher func(cfg *session.OAuthConfig, refreshToken string) (*session.TokenSet, error)

// refreshSession calls SSO's token endpoint with the SDK.
func refreshSession(cfg *session.OAuthConfig, refreshToken string) (*session.TokenSet, error) {
	flow, err := session.NewOAuthFlow(cfg)
	if err != nil {
		return nil, err
	}
	return flow.RefreshToken(refreshToken)
}

// Login returns dtwiz's session for environment. A stored session that
// requested the current Scopes and whose refresh token SSO still accepts is
// reused without opening the browser. Otherwise Login runs the browser login
// and replaces it.
//
// SSO's refresh tokens are opaque, so the only way to know whether a session
// still works is to use it.
func (c *Client) Login(ctx context.Context, environment string) (*Session, error) {
	environment = normalize(environment)
	if environment == "" {
		return nil, errors.New("no Dynatrace environment URL given")
	}
	if err := urls.IsDynatraceEnvironmentURL(environment); err != nil {
		return nil, err
	}

	ix, err := loadIndex()
	if err != nil {
		return nil, err
	}
	old := ix.find(environment)
	if old != nil && c.reusable(old) {
		s := old.session()
		s.Reused = true
		return s, nil
	}

	tokens, err := c.authenticate(ctx, oauthConfig(environment, Scopes))
	if err != nil {
		return nil, fmt.Errorf("browser login: %w", err)
	}
	if tokens.RefreshToken == "" {
		return nil, errors.New("browser login returned no refresh token")
	}

	r := record{
		Environment: environment,
		Requested:   slices.Clone(Scopes),
		Scopes:      strings.Fields(tokens.Scope),
		LoggedInAt:  time.Now().UTC(),
		Storage:     storageMode(),
	}
	if old != nil && old.Storage != r.Storage {
		if err := deleteRefreshToken(old); err != nil {
			return nil, fmt.Errorf("remove the previous session: %w", err)
		}
	}
	if err := saveRefreshToken(&r, tokens.RefreshToken); err != nil {
		return nil, fmt.Errorf("store the session: %w", err)
	}
	ix.put(r)
	if err := ix.save(); err != nil {
		return nil, err
	}
	return r.session(), nil
}

// reusable reports whether a stored session can serve a new login: it asked
// for every current scope, and SSO accepts its refresh token. When SSO
// rotates the refresh token, the new one is stored. Any failure means the
// session is replaced, so it is not an error.
func (c *Client) reusable(r *record) bool {
	for _, s := range Scopes {
		if !slices.Contains(r.Requested, s) {
			return false
		}
	}
	token, err := loadRefreshToken(r)
	if err != nil {
		return false
	}
	tokens, err := c.refresh(oauthConfig(r.Environment, Scopes), token)
	if err != nil {
		logger.Debug("stored dtwiz session no longer works, logging in again", "environment", r.Environment, "err", err)
		return false
	}
	if tokens.RefreshToken != "" && tokens.RefreshToken != token {
		if err := saveRefreshToken(r, tokens.RefreshToken); err != nil {
			return false
		}
	}
	return true
}

// MissingScopes returns the Scopes that s was not granted. SSO drops scopes
// the user's permissions don't allow, so a successful login can still lack
// what provisioning needs.
func MissingScopes(s *Session) []string {
	var missing []string
	for _, scope := range Scopes {
		if !slices.Contains(s.Scopes, scope) {
			missing = append(missing, scope)
		}
	}
	return missing
}
