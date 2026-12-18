package otelguide

import (
	"fmt"

	"github.com/dynatrace-oss/dtwiz/pkg/installer"
)

// FollowUp returns the call to action that the post-install watch footer
// shows for an entry that the user selected or that was detected.
func (lang Language) FollowUp() installer.FollowUp {
	if lang.isOther() {
		return installer.FollowUp{Title: "Browse OTel instrumentation walkthroughs", URL: lang.url()}
	}
	return installer.FollowUp{Title: fmt.Sprintf("Instrument your %s app", lang.name), URL: lang.url()}
}

// RuntimeFollowUp returns the call to action for a language that dtwiz
// instruments automatically, when part of the project still needs manual
// steps. slug is one of the Slug constants of this package; any other value is
// a programming error and panics.
func RuntimeFollowUp(slug string) installer.FollowUp {
	for _, lang := range runtimeGuides {
		if lang.slug == slug {
			return installer.FollowUp{Title: fmt.Sprintf("Finish instrumenting your %s app", lang.name), URL: lang.url()}
		}
	}
	panic(fmt.Sprintf("otelguide: no runtime guide for slug %q", slug))
}
