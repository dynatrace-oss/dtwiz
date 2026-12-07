// Package oauthlogin runs dtwiz's browser login and keeps the resulting
// sessions. dtwiz logs in with its own OAuth client and stores sessions in its
// own config and token storage. It reads dtctl's config only to suggest an
// environment, and never writes it.
//
// The session's refresh token is the only secret dtwiz stores. Provisioning
// exchanges it for an access token when it needs one.
package oauthlogin

import (
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/dynatrace-oss/dtctl/sdk/urls"
)

// Scopes is what dtwiz requests at login. The session only provisions dtwiz's
// platform token, so it needs the provisioning scopes and nothing that dtwiz's
// API calls use.
var Scopes = []string{
	"openid",
	"offline_access",
	"iam:service-users:create",
	"iam:service-users:use",
	"iam:bindings:write",
	"platform-token:tokens:write",
}

// ErrNoSession is returned when dtwiz has no session for the environment.
var ErrNoSession = errors.New("not logged in")

// Session describes a dtwiz login for one environment. It never holds a token.
type Session struct {
	Environment string
	// Scopes are the scopes the login was granted.
	Scopes []string
	// LoggedInAt is when the browser login completed.
	LoggedInAt time.Time
	// Reused is true when Login found a working session and did not open the browser.
	Reused bool
}

// Client runs logins and logouts against dtwiz's session storage.
type Client struct {
	authenticate Authenticator
	refresh      Refresher
}

// New returns a Client that logs in through the browser.
func New() *Client {
	return &Client{authenticate: browserLogin, refresh: refreshSession}
}

// NewWithAuthenticator returns a Client that uses authenticate instead of the
// browser and refresh instead of SSO's token endpoint. Tests use it to log in
// without a browser or network.
func NewWithAuthenticator(authenticate Authenticator, refresh Refresher) *Client {
	return &Client{authenticate: authenticate, refresh: refresh}
}

// normalize returns environment in canonical form: the https origin, without
// the path, query or trailing slash, so a URL copied from the browser
// ("https://abc12345.apps.dynatrace.com/ui/apps/...") names the environment.
// It returns "" for empty input.
func normalize(environment string) string {
	n := urls.Normalize(environment)
	u, err := url.Parse(n)
	if err != nil || u.Host == "" {
		return strings.TrimRight(n, "/")
	}
	return u.Scheme + "://" + u.Host
}
