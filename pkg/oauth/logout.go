package oauth

import (
	"fmt"
	"strings"
)

// Logout removes dtwiz's session for environment. With an empty environment
// it removes the only session, and fails when there are several. It returns
// ErrNoSession when there is nothing to remove.
func (c *Client) Logout(environment string) (*Session, error) {
	ix, err := loadIndex()
	if err != nil {
		return nil, err
	}
	r, err := selectRecord(ix, normalize(environment))
	if err != nil {
		return nil, err
	}
	s := r.session()
	if err := deleteSecrets(r); err != nil {
		return nil, fmt.Errorf("remove the stored session: %w", err)
	}
	ix.keepServiceUser(r)
	ix.remove(s.Environment)
	if err := ix.save(); err != nil {
		return nil, err
	}
	return s, nil
}

// selectRecord returns the session for environment, or the only session when
// environment is empty.
func selectRecord(ix *index, environment string) (*record, error) {
	if environment != "" {
		if r := ix.find(environment); r != nil {
			return r, nil
		}
		return nil, ErrNoSession
	}
	switch len(ix.Sessions) {
	case 0:
		return nil, ErrNoSession
	case 1:
		return &ix.Sessions[0], nil
	}
	envs := make([]string, len(ix.Sessions))
	for i, r := range ix.Sessions {
		envs[i] = r.Environment
	}
	return nil, fmt.Errorf("logged in to several environments (%s); choose one with --environment", strings.Join(envs, ", "))
}
