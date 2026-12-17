package otelguide_test

import (
	"strings"
	"testing"

	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/internal/otelguide"
)

func TestLanguageFollowUp_LanguageAndOther(t *testing.T) {
	tests := []struct {
		key  string
		want installer.FollowUp
	}{
		{key: "r", want: installer.FollowUp{Title: "Instrument your Ruby app", URL: "https://dt-url.net/otel-ruby"}},
		{key: "o", want: installer.FollowUp{Title: "Browse OTel instrumentation walkthroughs", URL: "https://dt-url.net/otel-walkthroughs"}},
	}

	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			// Arrange
			lang := mustByKey(t, tt.key)

			// Act
			got := lang.FollowUp()

			// Assert
			if got != tt.want {
				t.Errorf("FollowUp() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLanguageFollowUp_LinksAreShortLinks(t *testing.T) {
	// Arrange
	entries := otelguide.Entries()

	// Act
	urls := make(map[string]string, len(entries))
	for _, entry := range entries {
		urls[entry.Slug()] = entry.FollowUp().URL
	}

	// Assert
	for slug, url := range urls {
		want := "https://dt-url.net/otel-" + slug
		if slug == "other" {
			want = "https://dt-url.net/otel-walkthroughs"
		}
		if url != want {
			t.Errorf("link of %q = %q, want %q", slug, url, want)
		}
		if strings.Contains(url, "docs.dynatrace.com") {
			t.Errorf("link of %q is a direct docs URL: %q", slug, url)
		}
	}
}

func TestRuntimeFollowUp_KnownSlugs(t *testing.T) {
	tests := []struct {
		slug string
		want installer.FollowUp
	}{
		{slug: otelguide.SlugGo, want: installer.FollowUp{Title: "Finish instrumenting your Go app", URL: "https://dt-url.net/otel-go"}},
		{slug: otelguide.SlugDotnet, want: installer.FollowUp{Title: "Finish instrumenting your .NET app", URL: "https://dt-url.net/otel-dotnet"}},
		{slug: otelguide.SlugPython, want: installer.FollowUp{Title: "Finish instrumenting your Python app", URL: "https://docs.dynatrace.com/latest/ingest/opentelemetry/walkthroughs/python-auto"}},
		{slug: otelguide.SlugJava, want: installer.FollowUp{Title: "Finish instrumenting your Java app", URL: "https://docs.dynatrace.com/latest/ingest/opentelemetry/walkthroughs/java-auto"}},
		{slug: otelguide.SlugNodejs, want: installer.FollowUp{Title: "Finish instrumenting your Node.js app", URL: "https://docs.dynatrace.com/latest/ingest/opentelemetry/walkthroughs/nodejs"}},
	}

	for _, tt := range tests {
		t.Run(tt.slug, func(t *testing.T) {
			// Act
			got := otelguide.RuntimeFollowUp(tt.slug)

			// Assert
			if got != tt.want {
				t.Errorf("RuntimeFollowUp(%q) = %+v, want %+v", tt.slug, got, tt.want)
			}
		})
	}
}

func TestRuntimeFollowUp_UnknownSlugPanics(t *testing.T) {
	// Act & Assert
	defer func() {
		if recover() == nil {
			t.Error("RuntimeFollowUp(\"php\") did not panic")
		}
	}()
	otelguide.RuntimeFollowUp("php")
}
