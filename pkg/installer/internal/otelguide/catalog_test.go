package otelguide_test

import (
	"testing"

	"github.com/dynatrace-oss/dtwiz/pkg/installer/internal/otelguide"
)

func TestEntries_OrderAndKeys(t *testing.T) {
	// Arrange
	want := []struct{ key, slug string }{
		{"p", "php"},
		{"c", "cpp"},
		{"r", "ruby"},
		{"u", "rust"},
		{"e", "elixir"},
		{"l", "erlang"},
		{"o", "other"},
	}

	// Act
	entries := otelguide.Entries()

	// Assert
	if len(entries) != len(want) {
		t.Fatalf("Entries() returned %d entries, want %d", len(entries), len(want))
	}
	for i, entry := range entries {
		if entry.Key() != want[i].key || entry.Slug() != want[i].slug {
			t.Errorf("entry %d = (%q, %q), want (%q, %q)", i, entry.Key(), entry.Slug(), want[i].key, want[i].slug)
		}
	}
}

func TestEntries_KeysAreUnique(t *testing.T) {
	// Arrange
	seen := map[string]string{}

	// Act
	entries := otelguide.Entries()

	// Assert
	for _, entry := range entries {
		if entry.Key() == "s" {
			t.Errorf("entry %q uses the reserved skip key %q", entry.Slug(), entry.Key())
		}
		if other, duplicate := seen[entry.Key()]; duplicate {
			t.Errorf("key %q is used by %q and %q", entry.Key(), other, entry.Slug())
		}
		seen[entry.Key()] = entry.Slug()
	}
}

func TestEntries_ReturnsCopy(t *testing.T) {
	// Arrange
	entries := otelguide.Entries()
	entries[0] = otelguide.Language{}

	// Act
	again := otelguide.Entries()

	// Assert
	if again[0].Slug() != "php" {
		t.Errorf("Entries()[0] = %q after modifying an earlier result, want %q", again[0].Slug(), "php")
	}
}

func TestByKey_KnownKeys(t *testing.T) {
	tests := []struct {
		key      string
		wantSlug string
	}{
		{key: "p", wantSlug: "php"},
		{key: "u", wantSlug: "rust"},
		{key: "o", wantSlug: "other"},
	}

	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			// Act
			lang, ok := otelguide.ByKey(tt.key)

			// Assert
			if !ok || lang.Slug() != tt.wantSlug {
				t.Errorf("ByKey(%q) = (%q, %v), want (%q, true)", tt.key, lang.Slug(), ok, tt.wantSlug)
			}
		})
	}
}

func TestByKey_UnknownKeys(t *testing.T) {
	// "1" matters: the prompt looks up language keys before project numbers,
	// so a digit key would make the numbered project unreachable.
	for _, key := range []string{"x", "1"} {
		t.Run(key, func(t *testing.T) {
			// Act
			lang, ok := otelguide.ByKey(key)

			// Assert
			if ok {
				t.Errorf("ByKey(%q) = %q, want no match", key, lang.Slug())
			}
		})
	}
}

func TestBySlug_KnownAndUnknown(t *testing.T) {
	tests := []struct {
		slug   string
		wantOK bool
	}{
		{slug: "ruby", wantOK: true},
		{slug: "other", wantOK: true},
		{slug: "go", wantOK: false},
		{slug: "dotnet", wantOK: false},
		{slug: "", wantOK: false},
	}

	for _, tt := range tests {
		t.Run(tt.slug, func(t *testing.T) {
			// Act
			lang, ok := otelguide.BySlug(tt.slug)

			// Assert
			if ok != tt.wantOK {
				t.Fatalf("BySlug(%q) ok = %v, want %v", tt.slug, ok, tt.wantOK)
			}
			if ok && lang.Slug() != tt.slug {
				t.Errorf("BySlug(%q) = %q", tt.slug, lang.Slug())
			}
		})
	}
}

func TestCatalog_RuntimeGuidesAreNotOffered(t *testing.T) {
	// Arrange
	runtimeSlugs := map[string]bool{
		otelguide.SlugGo: true, otelguide.SlugDotnet: true, otelguide.SlugPython: true,
		otelguide.SlugJava: true, otelguide.SlugNodejs: true,
	}
	keys := "abcdefghijklmnopqrstuvwxyz"

	// Act
	var slugHits, keyHits, entryHits []string
	for slug := range runtimeSlugs {
		if _, found := otelguide.BySlug(slug); found {
			slugHits = append(slugHits, slug)
		}
	}
	for _, key := range keys {
		if lang, ok := otelguide.ByKey(string(key)); ok && runtimeSlugs[lang.Slug()] {
			keyHits = append(keyHits, string(key))
		}
	}
	for _, entry := range otelguide.Entries() {
		if runtimeSlugs[entry.Slug()] {
			entryHits = append(entryHits, entry.Slug())
		}
	}

	// Assert
	if len(slugHits) > 0 {
		t.Errorf("BySlug found the runtime guides %v", slugHits)
	}
	if len(keyHits) > 0 {
		t.Errorf("ByKey returned a runtime guide for keys %v", keyHits)
	}
	if len(entryHits) > 0 {
		t.Errorf("Entries() contains the runtime guides %v", entryHits)
	}
}
