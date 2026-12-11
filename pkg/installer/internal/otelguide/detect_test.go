package otelguide_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dynatrace-oss/dtwiz/pkg/installer/internal/otelguide"
)

func writeFiles(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte{}, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDetectInDir_Markers(t *testing.T) {
	tests := []struct {
		marker   string
		wantSlug string
	}{
		{marker: "composer.json", wantSlug: "php"},
		{marker: "Gemfile", wantSlug: "ruby"},
		{marker: "Cargo.toml", wantSlug: "rust"},
		{marker: "mix.exs", wantSlug: "elixir"},
		{marker: "rebar.config", wantSlug: "erlang"},
	}

	for _, tt := range tests {
		t.Run(tt.marker, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			writeFiles(t, dir, tt.marker)

			// Act
			lang, marker, ok := otelguide.DetectInDir(dir)

			// Assert
			if !ok {
				t.Fatalf("DetectInDir with %s found nothing", tt.marker)
			}
			if lang.Slug() != tt.wantSlug || marker != tt.marker {
				t.Errorf("DetectInDir = (%q, %q), want (%q, %q)", lang.Slug(), marker, tt.wantSlug, tt.marker)
			}
		})
	}
}

func TestDetectInDir_CppHasNoMarker(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	writeFiles(t, dir, "CMakeLists.txt", "main.cpp")

	// Act
	lang, _, ok := otelguide.DetectInDir(dir)

	// Assert
	if ok {
		t.Errorf("DetectInDir detected %q in a C++ directory, want no match", lang.Slug())
	}
}

func TestDetectInDir_EmptyDir(t *testing.T) {
	// Arrange
	dir := t.TempDir()

	// Act
	_, _, ok := otelguide.DetectInDir(dir)

	// Assert
	if ok {
		t.Error("DetectInDir detected a language in an empty directory")
	}
}

func TestDetectInDir_MarkerIsDirectory(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "Gemfile"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Act
	_, _, ok := otelguide.DetectInDir(dir)

	// Assert
	if ok {
		t.Error("DetectInDir accepted a directory named Gemfile as a marker")
	}
}

func TestDetectInDir_MarkerInSubdirectory(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	writeFiles(t, dir, filepath.Join("svc", "Cargo.toml"))

	// Act
	_, _, ok := otelguide.DetectInDir(dir)

	// Assert
	if ok {
		t.Error("DetectInDir found a marker in a subdirectory")
	}
}
