package oauth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Dynatrace/dtctl/sdk/httpclient"
	"github.com/Dynatrace/dtctl/sdk/session"

	"github.com/dynatrace-oss/dtwiz/pkg/logger"
)

// TokenScopes are the scopes of dtwiz's platform token: the list in the README,
// which is the one QuickStart grants.
var TokenScopes = []string{
	"data-acquisition:events:ingest", "data-acquisition:logs:ingest", "data-acquisition:metrics:ingest",
	"extensions:configurations:read", "extensions:configurations:write", "extensions:definitions:read", "extensions:definitions:write",
	"fleet-management:activegate.connection-info:read", "fleet-management:activegate.tokens:create",
	"fleet-management:activegates:download", "fleet-management:activegates:read", "fleet-management:activegates:write",
	"fleet-management:cluster-id:read", "fleet-management:container-images:read", "fleet-management:oneagent.connection-info:read",
	"fleet-management:oneagent.tokens:read", "fleet-management:oneagents:download", "fleet-management:public-addresses:read",
	"openpipeline:bizevents:ingest", "openpipeline:events:ingest", "openpipeline:events.custom:ingest", "openpipeline:events.davis:ingest",
	"openpipeline:events.sdlc:ingest", "openpipeline:events.sdlc.custom:ingest", "openpipeline:events.smartscape:ingest",
	"openpipeline:logs:ingest", "openpipeline:metrics:ingest", "openpipeline:security.events:ingest",
	"openpipeline:security.events.custom:ingest", "openpipeline:traces:ingest",
	"rum:frontends:write", "rum:manual-insertion-tags:read",
	"settings:objects:read", "settings:objects:write",
	"storage:buckets:read", "storage:entities:read", "storage:events:read", "storage:events:write", "storage:files:write",
	"storage:logs:read", "storage:logs:write", "storage:metrics:read", "storage:metrics:write", "storage:smartscape:read",
	"storage:spans:read", "storage:system:read",
}

// TokenScopesVersion identifies TokenScopes. Raise it whenever TokenScopes
// changes, so dtwiz replaces tokens created with the old list.
const TokenScopesVersion = 1

// ProvisioningPermissions are the IAM permissions a user needs for dtwiz to
// create its service user and token.
var ProvisioningPermissions = []string{"iam:service-users:create", "iam:service-users:use", "iam:bindings:write"}

// ErrProvisioningNotAllowed is returned when the tenant refuses to create the
// service user, the binding or the token because of the user's permissions.
var ErrProvisioningNotAllowed = errors.New("your user is not allowed to create dtwiz's service user and token")

// policyIDs are the DtWiz Ingestion User policy on each SSO stage.
var policyIDs = map[session.Environment]string{
	session.EnvironmentProd: "b803f44e-6241-4364-a705-8bc906a439d6",
	session.EnvironmentDev:  "1d105af2-73c2-4595-9942-8bfaf9462cfc",
	session.EnvironmentHard: "c14fab06-d51a-4b4d-a861-c51bb31cef31",
}

const (
	serviceUserTag = "dtwiz"
	iamPath        = "/platform-reserved/iam/v2"
	bindingExists  = "already exists"
)

// PlatformToken is dtwiz's platform token for an environment.
type PlatformToken struct {
	Token string
	// ServiceUser is the UUID of the service user the token belongs to.
	ServiceUser string
	// ServiceUserName is the service user's display name, or "" for a
	// service user created before dtwiz stored names.
	ServiceUserName string
	// Created is true when the token was created by this call, not loaded.
	Created bool
	// CreatedAt is when dtwiz created the token, or the zero time for a token
	// stored before dtwiz recorded it.
	CreatedAt time.Time
}

// PlatformToken returns dtwiz's platform token for environment. A stored token
// created with the current TokenScopesVersion is returned as is. Otherwise the
// session creates one, as QuickStart does: it creates a service user (once),
// binds the DtWiz Ingestion User policy to it and creates a token on its
// behalf. It returns ErrNoSession when dtwiz isn't logged in to environment.
func (c *Client) PlatformToken(ctx context.Context, environment string) (*PlatformToken, error) {
	ix, err := loadIndex()
	if err != nil {
		return nil, err
	}
	r := ix.find(normalize(environment))
	if r == nil {
		return nil, ErrNoSession
	}
	if r.TokenVersion == TokenScopesVersion {
		token, err := loadSecret(r, secretPlatformToken)
		if err == nil {
			return &PlatformToken{Token: token, ServiceUser: r.ServiceUser, ServiceUserName: r.ServiceUserName, CreatedAt: r.TokenCreatedAt}, nil
		}
		if !errors.Is(err, ErrNoSession) {
			return nil, fmt.Errorf("read dtwiz's platform token: %w", err)
		}
	}

	access, err := c.accessToken(r)
	if err != nil {
		return nil, fmt.Errorf("%w: the session no longer works, run dtwiz auth login (%v)", ErrNoSession, err)
	}
	api, err := httpclient.New(c.apiBase(r.Environment), httpclient.WithToken(access))
	if err != nil {
		return nil, err
	}
	iam := &iamClient{ctx: ctx, api: api}

	created := false
	if r.ServiceUser == "" {
		if err := c.newServiceUser(ix, r, iam, access); err != nil {
			return nil, err
		}
		created = true
	}
	policy := policyIDs[oauthConfig(r.Environment, nil).Environment]
	token, err := iam.issueToken(policy, r)
	if errors.Is(err, errServiceUserGone) && !created {
		// An admin deleted the service user. Its token is gone with it, so
		// dtwiz starts over with a new service user.
		logger.Verbose("dtwiz's service user no longer exists, creating a new one", "uuid", r.ServiceUser)
		if err := c.newServiceUser(ix, r, iam, access); err != nil {
			return nil, err
		}
		token, err = iam.issueToken(policy, r)
	}
	if err != nil {
		return nil, err
	}
	if err := saveSecret(r, secretPlatformToken, token); err != nil {
		return nil, fmt.Errorf("store dtwiz's platform token: %w", err)
	}
	r.TokenVersion, r.TokenCreatedAt = TokenScopesVersion, time.Now().UTC()
	if err := ix.save(); err != nil {
		return nil, err
	}
	return &PlatformToken{Token: token, ServiceUser: r.ServiceUser, ServiceUserName: r.ServiceUserName, Created: true, CreatedAt: r.TokenCreatedAt}, nil
}

// DiscardPlatformToken drops dtwiz's stored platform token for environment, so
// the next PlatformToken call creates a new one. Use it when the tenant rejects
// the token, for example because an admin deleted its service user. The
// service user is kept: if it is gone, PlatformToken creates a new one. It
// returns ErrNoSession when dtwiz isn't logged in to environment.
func DiscardPlatformToken(environment string) error {
	ix, err := loadIndex()
	if err != nil {
		return err
	}
	r := ix.find(normalize(environment))
	if r == nil {
		return ErrNoSession
	}
	if err := deleteSecret(r, secretPlatformToken); err != nil {
		return fmt.Errorf("remove dtwiz's platform token: %w", err)
	}
	r.TokenVersion, r.TokenCreatedAt = 0, time.Time{}
	return ix.save()
}

// newServiceUser creates dtwiz's service user and saves it in r at once: the
// tenant API can't list service users, so a lost UUID would mean a second
// service user on the next run.
func (c *Client) newServiceUser(ix *index, r *record, iam *iamClient, access string) error {
	name := serviceUserName(access)
	user, group, err := iam.createServiceUser(name)
	if err != nil {
		return err
	}
	r.ServiceUser, r.ServiceUserGroup, r.ServiceUserName = user, group, name
	return ix.save()
}

// apiBase returns the URL the IAM calls go to: the environment, unless a test
// replaced it.
func (c *Client) apiBase(environment string) string {
	if c.api != "" {
		return c.api
	}
	return environment
}

// serviceUserName names the service user after the person, like QuickStart's
// "quickstart-service-user (<email>)", so admins can tell whose it is.
func serviceUserName(accessToken string) string {
	if email := jwtClaim(accessToken, "email"); email != "" {
		return "dtwiz-service-user (" + email + ")"
	}
	return "dtwiz-service-user"
}

// jwtClaim returns a string claim from a JWT's payload without verifying it.
func jwtClaim(token, claim string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims map[string]any
	if json.Unmarshal(payload, &claims) != nil {
		return ""
	}
	s, _ := claims[claim].(string)
	return s
}

// iamClient calls the tenant's reserved IAM API, the one QuickStart uses.
type iamClient struct {
	ctx context.Context
	api *httpclient.Client
}

func (c *iamClient) post(path string, body, out any) error {
	req := c.api.HTTP().R().SetContext(c.ctx).SetBody(body)
	if out != nil {
		req.SetResult(out)
	}
	resp, err := req.Post(iamPath + path)
	if err != nil {
		return err
	}
	if err := httpclient.CheckResponse(resp); err != nil {
		if errors.Is(err, httpclient.ErrForbidden) {
			return fmt.Errorf("%w: %v", ErrProvisioningNotAllowed, err)
		}
		return err
	}
	return nil
}

func (c *iamClient) createServiceUser(name string) (user, group string, err error) {
	var out struct {
		UUID      string `json:"uuid"`
		GroupUUID string `json:"groupUuid"`
	}
	body := map[string]any{
		"name":        name,
		"description": "Created by dtwiz auth login. Holds dtwiz's platform token.",
		"tags":        []string{serviceUserTag},
	}
	if err := c.post("/service-users", body, &out); err != nil {
		return "", "", fmt.Errorf("create dtwiz's service user: %w", err)
	}
	if out.UUID == "" || out.GroupUUID == "" {
		return "", "", errors.New("create dtwiz's service user: the response has no service user or group")
	}
	logger.Debug("created dtwiz service user", "uuid", out.UUID)
	return out.UUID, out.GroupUUID, nil
}

// errServiceUserGone means the IAM API no longer knows dtwiz's service user
// or its group, because an admin deleted it.
var errServiceUserGone = errors.New("dtwiz's service user no longer exists")

// issueToken binds policy to r's service user and creates a token for it.
func (c *iamClient) issueToken(policy string, r *record) (string, error) {
	if err := c.bind(policy, r.ServiceUserGroup); err != nil {
		return "", err
	}
	return c.createToken(r.ServiceUser)
}

// bind binds policy to the service user's group. A binding that already
// exists counts as success, as in QuickStart.
func (c *iamClient) bind(policy, group string) error {
	err := c.post("/bindings/"+url.PathEscape(policy), map[string]any{"groups": []string{group}}, nil)
	var apiErr *httpclient.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusBadRequest && strings.Contains(err.Error(), bindingExists) {
		return nil
	}
	if errors.Is(err, httpclient.ErrNotFound) {
		return fmt.Errorf("bind the DtWiz Ingestion User policy: %w (%v)", errServiceUserGone, err)
	}
	if err != nil {
		return fmt.Errorf("bind the DtWiz Ingestion User policy: %w", err)
	}
	return nil
}

func (c *iamClient) createToken(serviceUser string) (string, error) {
	var out struct {
		Token string `json:"token"`
	}
	body := map[string]any{
		"name":     fmt.Sprintf("dtwiz (scopes v%d)", TokenScopesVersion),
		"scope":    TokenScopes,
		"userUuid": serviceUser,
		"tags":     []string{serviceUserTag},
	}
	err := c.post("/platform-token", body, &out)
	if errors.Is(err, httpclient.ErrNotFound) {
		return "", fmt.Errorf("create the token: %w (%v)", errServiceUserGone, err)
	}
	if err != nil {
		return "", fmt.Errorf("create the token: %w", err)
	}
	if out.Token == "" {
		return "", errors.New("create the token: the response has no token")
	}
	return out.Token, nil
}
