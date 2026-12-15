package otelguide_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/fatih/color"

	"github.com/dynatrace-oss/dtwiz/pkg/installer/internal/otelguide"
)

func disableColor(t *testing.T) {
	t.Helper()
	previous := color.NoColor
	color.NoColor = true
	t.Cleanup(func() { color.NoColor = previous })
}

func mustByKey(t *testing.T, key string) otelguide.Language {
	t.Helper()
	lang, ok := otelguide.ByKey(key)
	if !ok {
		t.Fatalf("ByKey(%q) found nothing", key)
	}
	return lang
}

func TestPrintMenu_HeadingAndLines(t *testing.T) {
	// Arrange
	disableColor(t)
	var buf bytes.Buffer
	want := []string{
		"  dtwiz cannot instrument these languages automatically.",
		"  Select one to install the OTel Collector and follow its guide to instrument your app:",
		"  [p]  PHP             https://dt-url.net/otel-php",
		"  [c]  C++             https://dt-url.net/otel-cpp",
		"  [r]  Ruby            https://dt-url.net/otel-ruby",
		"  [u]  Rust            https://dt-url.net/otel-rust",
		"  [e]  Elixir          https://dt-url.net/otel-elixir",
		"  [l]  Erlang          https://dt-url.net/otel-erlang",
		"  [o]  Other language  https://dt-url.net/otel-walkthroughs",
	}

	// Act
	otelguide.PrintMenu(&buf)

	// Assert
	got := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("PrintMenu output:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestPrintSelected_Language(t *testing.T) {
	// Arrange
	var buf bytes.Buffer
	php := mustByKey(t, "p")
	want := "  dtwiz cannot instrument PHP automatically.\n" +
		"  Follow the instrumentation guide: https://dt-url.net/otel-php\n"

	// Act
	otelguide.PrintSelected(&buf, php)

	// Assert
	if buf.String() != want {
		t.Errorf("PrintSelected(PHP) =\n%q\nwant\n%q", buf.String(), want)
	}
}

func TestPrintSelected_Other(t *testing.T) {
	// Arrange
	var buf bytes.Buffer
	other := mustByKey(t, "o")
	want := "  Follow the OpenTelemetry instrumentation guides: https://dt-url.net/otel-walkthroughs\n"

	// Act
	otelguide.PrintSelected(&buf, other)

	// Assert
	if buf.String() != want {
		t.Errorf("PrintSelected(Other) =\n%q\nwant\n%q", buf.String(), want)
	}
}

func TestPrintDetected_Rust(t *testing.T) {
	// Arrange
	var buf bytes.Buffer
	rust := mustByKey(t, "u")
	want := "  Rust project detected in ./rust-app (Cargo.toml).\n" +
		"  dtwiz cannot instrument Rust automatically.\n" +
		"  Follow the instrumentation guide: https://dt-url.net/otel-rust\n"

	// Act
	otelguide.PrintDetected(&buf, rust, "./rust-app", "Cargo.toml")

	// Assert
	if buf.String() != want {
		t.Errorf("PrintDetected(Rust) =\n%q\nwant\n%q", buf.String(), want)
	}
}

func TestFooterLine_LanguageAndOther(t *testing.T) {
	tests := []struct {
		key       string
		wantTitle string
		wantURL   string
	}{
		{key: "r", wantTitle: "Instrument your Ruby app", wantURL: "https://dt-url.net/otel-ruby"},
		{key: "o", wantTitle: "Browse OTel instrumentation walkthroughs", wantURL: "https://dt-url.net/otel-walkthroughs"},
	}

	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			// Arrange
			lang := mustByKey(t, tt.key)

			// Act
			title, url := otelguide.FooterLine(lang)

			// Assert
			if title != tt.wantTitle || url != tt.wantURL {
				t.Errorf("FooterLine = (%q, %q), want (%q, %q)", title, url, tt.wantTitle, tt.wantURL)
			}
		})
	}
}
