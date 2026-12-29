package oauth

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/Dynatrace/dtctl/sdk/urls"
	"github.com/zalando/go-keyring"
)

// EnvTokenStorage selects where dtwiz keeps refresh tokens. "file" stores them
// in files readable only by the user, for systems without an OS keyring such
// as containers, CI runners and sandboxed shells. Anything else uses the OS
// keyring.
const EnvTokenStorage = "DTWIZ_TOKEN_STORAGE"

const (
	keyringService = "dtwiz"
	storageKeyring = "keyring"
	storageFile    = "file"
	indexFile      = "auth.json"
	tokenDir       = "tokens"
)

// record is one session in dtwiz's auth config. It holds no secret.
type record struct {
	Environment string `json:"environment"`
	// Requested are the scopes the login asked for; Scopes are those granted.
	Requested  []string  `json:"requested_scopes"`
	Scopes     []string  `json:"scopes"`
	LoggedInAt time.Time `json:"logged_in_at"`
	Storage    string    `json:"storage"`
	// ServiceUser is the UUID of the service user dtwiz created. The tenant
	// API can't list service users, so dtwiz has to remember it.
	ServiceUser string `json:"service_user,omitempty"`
	// ServiceUserName is the service user's display name, for dtwiz status.
	ServiceUserName string `json:"service_user_name,omitempty"`
	// ServiceUserGroup is the service user's group, which policies bind to.
	ServiceUserGroup string `json:"service_user_group,omitempty"`
	// TokenVersion is the TokenScopesVersion of the stored platform token, or
	// 0 when none is stored.
	TokenVersion int `json:"token_version,omitempty"`
	// TokenCreatedAt is when dtwiz created the stored platform token. It is
	// zero for tokens stored before dtwiz recorded it.
	TokenCreatedAt time.Time `json:"token_created_at,omitzero"`
}

func (r *record) session() *Session {
	return &Session{
		Environment:     r.Environment,
		Scopes:          slices.Clone(r.Scopes),
		LoggedInAt:      r.LoggedInAt,
		ServiceUser:     r.ServiceUser,
		ServiceUserName: r.ServiceUserName,
	}
}

// index is dtwiz's auth config: the environments dtwiz is logged in to.
type index struct {
	Sessions []record `json:"sessions"`
	// LoggedOut keeps the service users of sessions that were logged out, so
	// the next login reuses the service user instead of creating another.
	LoggedOut []serviceUser `json:"logged_out_service_users,omitempty"`
}

// serviceUser is a service user dtwiz created for an environment.
type serviceUser struct {
	Environment string `json:"environment"`
	UUID        string `json:"uuid"`
	Group       string `json:"group"`
	Name        string `json:"name,omitempty"`
}

// keepServiceUser remembers r's service user after r is removed.
func (ix *index) keepServiceUser(r *record) {
	if r.ServiceUser == "" {
		return
	}
	ix.takeServiceUser(r.Environment)
	ix.LoggedOut = append(ix.LoggedOut, serviceUser{Environment: r.Environment, UUID: r.ServiceUser, Group: r.ServiceUserGroup, Name: r.ServiceUserName})
}

// takeServiceUser returns and forgets the service user kept for
// environment, or nil.
func (ix *index) takeServiceUser(environment string) *serviceUser {
	host := urls.Host(environment)
	for i, u := range ix.LoggedOut {
		if urls.Host(u.Environment) == host {
			ix.LoggedOut = slices.Delete(ix.LoggedOut, i, i+1)
			return &u
		}
	}
	return nil
}

// configDir returns dtwiz's config directory.
func configDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find the user config directory: %w", err)
	}
	return filepath.Join(dir, "dtwiz"), nil
}

func loadIndex() (*index, error) {
	dir, err := configDir()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, indexFile))
	if errors.Is(err, os.ErrNotExist) {
		return &index{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read dtwiz auth config: %w", err)
	}
	var ix index
	if err := json.Unmarshal(data, &ix); err != nil {
		return nil, fmt.Errorf("parse dtwiz auth config: %w", err)
	}
	return &ix, nil
}

func (ix *index) save() error {
	dir, err := configDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create dtwiz config directory: %w", err)
	}
	data, err := json.MarshalIndent(ix, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, indexFile), data, 0o600); err != nil {
		return fmt.Errorf("write dtwiz auth config: %w", err)
	}
	return nil
}

// find returns the session for environment, matched by host, or nil.
func (ix *index) find(environment string) *record {
	host := urls.Host(environment)
	for i := range ix.Sessions {
		if urls.Host(ix.Sessions[i].Environment) == host {
			return &ix.Sessions[i]
		}
	}
	return nil
}

// put adds r, replacing any session for the same environment.
func (ix *index) put(r record) {
	if existing := ix.find(r.Environment); existing != nil {
		*existing = r
		return
	}
	ix.Sessions = append(ix.Sessions, r)
}

func (ix *index) remove(environment string) {
	host := urls.Host(environment)
	ix.Sessions = slices.DeleteFunc(ix.Sessions, func(r record) bool {
		return urls.Host(r.Environment) == host
	})
}

// storageMode returns where new refresh tokens go.
func storageMode() string {
	if os.Getenv(EnvTokenStorage) == storageFile {
		return storageFile
	}
	return storageKeyring
}

// The secrets dtwiz stores per environment.
const (
	secretRefreshToken  = "refresh-token"
	secretPlatformToken = "platform-token"
)

// secretKey names a secret in the keyring and in the token directory. The
// refresh token keeps the bare host, the key dtwiz has used since login
// shipped.
func secretKey(environment, kind string) string {
	if kind == secretRefreshToken {
		return urls.Host(environment)
	}
	return urls.Host(environment) + "." + kind
}

func tokenFile(environment, kind string) (string, error) {
	dir, err := configDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, tokenDir, secretKey(environment, kind)), nil
}

// saveSecret stores a secret for r's environment in r.Storage.
func saveSecret(r *record, kind, value string) error {
	if r.Storage == storageFile {
		path, err := tokenFile(r.Environment, kind)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return fmt.Errorf("create token directory: %w", err)
		}
		return os.WriteFile(path, []byte(value), 0o600)
	}
	if err := keyring.Set(keyringService, secretKey(r.Environment, kind), value); err != nil {
		return fmt.Errorf("%w; to store it in a file instead, set %s=file", err, EnvTokenStorage)
	}
	return nil
}

// loadSecret returns a stored secret for r, or ErrNoSession.
func loadSecret(r *record, kind string) (string, error) {
	if r.Storage == storageFile {
		path, err := tokenFile(r.Environment, kind)
		if err != nil {
			return "", err
		}
		data, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			return "", ErrNoSession
		}
		return string(data), err
	}
	value, err := keyring.Get(keyringService, secretKey(r.Environment, kind))
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNoSession
	}
	return value, err
}

// deleteSecrets removes every secret stored for r. Secrets that are already
// gone are not an error.
func deleteSecrets(r *record) error {
	for _, kind := range []string{secretRefreshToken, secretPlatformToken} {
		if err := deleteSecret(r, kind); err != nil {
			return err
		}
	}
	return nil
}

// deleteSecret removes one of r's secrets. A secret that is already gone is
// not an error.
func deleteSecret(r *record, kind string) error {
	if r.Storage == storageFile {
		path, err := tokenFile(r.Environment, kind)
		if err != nil {
			return err
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := keyring.Delete(keyringService, secretKey(r.Environment, kind)); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}
