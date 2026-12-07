package oauthlogin

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/dynatrace-oss/dtctl/sdk/urls"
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
}

func (r *record) session() *Session {
	return &Session{
		Environment: r.Environment,
		Scopes:      slices.Clone(r.Scopes),
		LoggedInAt:  r.LoggedInAt,
	}
}

// index is dtwiz's auth config: the environments dtwiz is logged in to.
type index struct {
	Sessions []record `json:"sessions"`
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

func tokenFile(environment string) (string, error) {
	dir, err := configDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, tokenDir, urls.Host(environment)), nil
}

// saveRefreshToken stores the refresh token for r's environment in r.Storage.
func saveRefreshToken(r *record, token string) error {
	if r.Storage == storageFile {
		path, err := tokenFile(r.Environment)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return fmt.Errorf("create token directory: %w", err)
		}
		return os.WriteFile(path, []byte(token), 0o600)
	}
	if err := keyring.Set(keyringService, urls.Host(r.Environment), token); err != nil {
		return fmt.Errorf("%w; to store it in a file instead, set %s=file", err, EnvTokenStorage)
	}
	return nil
}

// loadRefreshToken returns the stored refresh token for r, or ErrNoSession.
func loadRefreshToken(r *record) (string, error) {
	if r.Storage == storageFile {
		path, err := tokenFile(r.Environment)
		if err != nil {
			return "", err
		}
		data, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			return "", ErrNoSession
		}
		return string(data), err
	}
	token, err := keyring.Get(keyringService, urls.Host(r.Environment))
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNoSession
	}
	return token, err
}

// deleteRefreshToken removes the stored refresh token for r. A token that is
// already gone is not an error.
func deleteRefreshToken(r *record) error {
	if r.Storage == storageFile {
		path, err := tokenFile(r.Environment)
		if err != nil {
			return err
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := keyring.Delete(keyringService, urls.Host(r.Environment)); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}
