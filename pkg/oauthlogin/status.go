package oauthlogin

// List returns dtwiz's sessions in the order they were first created.
func List() ([]Session, error) {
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
