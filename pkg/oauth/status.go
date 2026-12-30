package oauth

// ListSessions returns dtwiz's sessions in the order they were first created.
func ListSessions() ([]Session, error) {
	ix, err := loadIndex()
	if err != nil {
		return nil, err
	}
	out := make([]Session, len(ix.Sessions))
	for i := range ix.Sessions {
		out[i] = *ix.Sessions[i].session()
	}
	return out, nil
}

// HasSession reports whether dtwiz is logged in to environment. It reads only
// dtwiz's auth config.
func HasSession(environment string) bool {
	ix, err := loadIndex()
	return err == nil && ix.find(normalize(environment)) != nil
}

// StoredPlatformToken returns dtwiz's stored platform token for environment
// without calling the tenant, even when its scope list is out of date. It
// returns ErrNoSession when dtwiz isn't logged in to environment or has no
// token stored for it.
func StoredPlatformToken(environment string) (*PlatformToken, error) {
	ix, err := loadIndex()
	if err != nil {
		return nil, err
	}
	r := ix.find(normalize(environment))
	if r == nil || r.TokenVersion == 0 {
		return nil, ErrNoSession
	}
	token, err := loadSecret(r, secretPlatformToken)
	if err != nil {
		return nil, err
	}
	return &PlatformToken{Token: token, ServiceUser: r.ServiceUser, ServiceUserName: r.ServiceUserName, CreatedAt: r.TokenCreatedAt}, nil
}
