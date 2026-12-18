package installer

// FollowUp is a call to action in the post-install watch footer. It points
// the user to a guide for steps that dtwiz could not do automatically.
// The zero value means that there is nothing to show.
type FollowUp struct {
	// Title is the call to action, for example "Instrument your PHP app".
	Title string
	// URL is the guide link.
	URL string
}

// IsZero reports whether there is nothing to show.
func (followUp FollowUp) IsZero() bool { return followUp.URL == "" }
