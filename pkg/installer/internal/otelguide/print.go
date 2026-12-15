package otelguide

import (
	"fmt"
	"io"

	"github.com/dynatrace-oss/dtwiz/pkg/display"
)

// PrintMenu prints the heading and one line per entry, with its key, name and
// guide link, for the project prompt.
func PrintMenu(w io.Writer) {
	display.ColorMuted.Fprintln(w, "  dtwiz cannot instrument these languages automatically.")
	display.ColorMuted.Fprintln(w, "  Select one to install the OTel Collector and follow its guide to instrument your app:")
	for _, lang := range catalog {
		fmt.Fprintf(w, "  [%s]  %-14s  %s\n", lang.key, lang.name, lang.url())
	}
}

// PrintSelected prints the guidance for an entry the user selected in the
// project prompt.
func PrintSelected(w io.Writer, lang Language) {
	if lang.isOther() {
		fmt.Fprintf(w, "  Follow the OpenTelemetry instrumentation guides: %s\n", lang.url())
		return
	}
	fmt.Fprintf(w, "  dtwiz cannot instrument %s automatically.\n", lang.name)
	fmt.Fprintf(w, "  Follow the instrumentation guide: %s\n", lang.url())
}

// PrintDetected prints the guidance for a language found by its marker in dir.
// dir is printed as the user passed it.
func PrintDetected(w io.Writer, lang Language, dir, marker string) {
	fmt.Fprintf(w, "  %s project detected in %s (%s).\n", lang.name, dir, marker)
	PrintSelected(w, lang)
}

// FooterLine returns the title and the guide link that the post-install watch
// footer shows for an entry.
func FooterLine(lang Language) (title, url string) {
	if lang.isOther() {
		return "Browse OTel instrumentation walkthroughs", lang.url()
	}
	return fmt.Sprintf("Instrument your %s app", lang.name), lang.url()
}
