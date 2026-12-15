// Package otelguide holds the languages that dtwiz cannot instrument with
// OpenTelemetry automatically, and prints the guidance that points the user to
// the Dynatrace instrumentation guide of each.
package otelguide

// shortLinkPrefix is the dt-url.net prefix of every language guide. Short links
// are used instead of docs.dynatrace.com URLs because they stay stable when the
// documentation moves.
const shortLinkPrefix = "https://dt-url.net/otel-"

// otherSlug identifies the "Other language" entry, which links to the
// walkthroughs overview instead of a language guide.
const otherSlug = "other"

// otherURL is the guide link of the "Other language" entry.
const otherURL = shortLinkPrefix + "walkthroughs"

// Language is one entry of the catalog: a language that dtwiz cannot
// instrument automatically, or the "Other language" entry.
type Language struct {
	key     string
	name    string
	slug    string
	markers []string
}

// Key returns the single-character key that selects the entry in the project prompt.
func (lang Language) Key() string { return lang.key }

// Slug returns the stable identifier of the entry, for example "php" or "other".
func (lang Language) Slug() string { return lang.slug }

// isOther reports whether the entry is the "Other language" entry.
func (lang Language) isOther() bool { return lang.slug == otherSlug }

// url returns the guide link of the entry.
func (lang Language) url() string {
	if lang.isOther() {
		return otherURL
	}
	return shortLinkPrefix + lang.slug
}

// catalog lists the entries in prompt order. "Other language" stays last.
var catalog = []Language{
	{key: "p", name: "PHP", slug: "php", markers: []string{"composer.json"}},
	{key: "c", name: "C++", slug: "cpp"},
	{key: "r", name: "Ruby", slug: "ruby", markers: []string{"Gemfile"}},
	{key: "u", name: "Rust", slug: "rust", markers: []string{"Cargo.toml"}},
	{key: "e", name: "Elixir", slug: "elixir", markers: []string{"mix.exs"}},
	{key: "l", name: "Erlang", slug: "erlang", markers: []string{"rebar.config"}},
	{key: "o", name: "Other language", slug: otherSlug},
}

// Entries returns all entries in prompt order, with "Other language" last.
func Entries() []Language {
	entries := make([]Language, len(catalog))
	copy(entries, catalog)
	return entries
}

// ByKey returns the entry selected by key in the project prompt.
func ByKey(key string) (Language, bool) {
	for _, lang := range catalog {
		if lang.key == key {
			return lang, true
		}
	}
	return Language{}, false
}

// BySlug returns the entry with the given slug.
func BySlug(slug string) (Language, bool) {
	for _, lang := range catalog {
		if lang.slug == slug {
			return lang, true
		}
	}
	return Language{}, false
}
