# Design

## Context

See proposal.md (Why) for the motivation. The current-state facts that shape the approach:

- `manualLanguages` and `activeManualLanguages()` in `pkg/installer/otel/otel.go` hold the letter list. The list still contains Go (`g`) and .NET (`n`); `activeManualLanguages()` filters them out because both are auto-instrumented now.
- `printProjectList()` prints the numbered projects, then the letter list, then `[s]`. `selectProject()` returns `(detectedProject, slug string, ok bool)`; a non-empty slug means a letter was selected.
- `InstallOtelCollectorWithProject()` returns the slug to `cmd/install.go` and `cmd/setup.go`. Both pass it unchanged to `installer.WatchIngestOtelWithEvent()` in `pkg/installer/ingest_watch.go`.
- `ingest_watch.go` has its own `otelLangNames` map and builds the footer link as `"https://dt-url.net/otel-" + slug`, with a special case for `"other"` that links to `https://dt-url.net/otel-walkthroughs`.
- `inferRuntimeFromPath()` checks Java, Node.js, Python, Go and .NET markers in that order and returns `""` for anything else. `InstallOtelCollectorWithProject()` then returns `could not detect runtime from project path: <path>` before any preview.
- When a supported runtime yields a `nil` plan (for example the Go plan), the `--project` path already continues and installs only the collector. This change gives unsupported languages the same outcome.
- `pkg/installer/internal/` already exists (it holds `extensiontest`), so Go's `internal` import rule already scopes it to `pkg/installer/...`.
- `display.Hyperlink(text, url)` falls back to `text: url` on non-TTY output.
- Existing tests that assert the old text or the Go and .NET exclusion: `TestPrintProjectList_*` and `TestActiveManualLanguages_ExcludesGo` in `otel_test.go`, `TestActiveManualLanguages_DotNetNotOffered` in `dotnet_project_test.go`.

External facts, checked on 2026-12-11:

- `https://dt-url.net/otel-php` redirects (303) to `https://docs.dynatrace.com/docs/ingest-from/opentelemetry/walkthroughs/php`.
- `https://dt-url.net/otel-walkthroughs` redirects (303) to `https://opentelemetry.io/docs/languages/other/`. This target is intended.
- The `docs.dynatrace.com/.../walkthroughs/<x>` pages for `cpp`, `elixir`, `erlang`, `php`, `ruby` and `rust` all load.
- `https://dt-url.net/otel-cpp`, `-ruby`, `-rust`, `-elixir` and `-erlang` each redirect (303) to `https://docs.dynatrace.com/docs/ingest-from/opentelemetry/walkthroughs/<x>` with the same `<x>` (verified for task 1.1).

## Goals / Non-Goals

**Goals:**

- One catalog in one package owns the names, keys, links, markers and user-facing text of the unsupported languages.
- The public surface of that package is the minimum its two callers need.

**Non-Goals:**

- Per-call include or exclude toggles and convenience wrappers. There is one fixed set and two callers. Add them in a later change if a second set appears (see D3).
- The Go and .NET fallback links (`goWalkthrough` in `golang_plan.go`, `dotNetWalkthrough` in `dotnet_plan.go`). When these plans cannot instrument a project, fully or partly, their `printManualSteps` already prints the reason and the link during `Execute()`. What is missing is that the watch footer does not repeat the link, because a plan cannot report a fallback back to `cmd/`. Closing that gap changes the `InstrumentationPlan` contract for all runtimes and would bring Go and .NET back into the catalog (against D8), so it goes to a follow-up change: the watch footer repeats the walkthrough link after a fallback, and the catalog becomes the single source of all walkthrough links.
- Unsupported-language markers in the recursive scan. The proposal keeps the scan unchanged; marking letter entries as "found" is a possible follow-up.
- Reusing the marker table of `pkg/analyzer/detect_project.go`. It lacks Elixir and Erlang, and the installer does not import the analyzer today. A follow-up can unify both tables.

## Decisions

### D1. The catalog lives in `pkg/installer/internal/otelguide`

New package `otelguide` with files `catalog.go` (entries and lookups), `detect.go` (marker check) and `print.go` (all user-facing text).

```text
cmd/install.go, cmd/setup.go          (pass the slug string only)
        |
        v
pkg/installer/otel  ------------+
        |                       |
        v                       v
pkg/installer/ingest_watch.go   |
        |                       |
        +--------> pkg/installer/internal/otelguide
```

Both callers are under `pkg/installer/`, so `internal` keeps the package invisible to `cmd/` and everything else.

- *Alternative:* `pkg/installer/otel/internal/otelguide` (rejected because `ingest_watch.go` in `pkg/installer` cannot import it, so `otelLangNames` would stay a second copy).
- *Alternative:* a top-level `internal/` (rejected because `cmd/` does not need the package, and the repository has no top-level `internal/`).

### D2. The slug string stays the handle across `cmd/`

`InstallOtelCollector*` keep returning a `string` slug (`"php"`, `"other"`, `""`), and `WatchIngestOtelWithEvent` keeps taking it. The watch resolves the slug through `otelguide.BySlug`.

- *Alternative:* return an `otelguide.Language` value (rejected because `cmd/` cannot import an `internal` package under `pkg/installer`, so the type would force the package to become public).

### D3. The package exposes lookups and print functions, no options

```go
package otelguide

type Language struct{ /* unexported: key, name, slug, markers */ }

func (l Language) Key() string
func (l Language) Slug() string

func Entries() []Language                     // fixed order, Other last
func ByKey(key string) (Language, bool)       // "p" -> PHP, "o" -> Other
func BySlug(slug string) (Language, bool)     // "php" -> PHP
func DetectInDir(dir string) (lang Language, marker string, ok bool)

func PrintMenu(w io.Writer)                                  // heading + letter lines
func PrintSelected(w io.Writer, lang Language)               // on prompt selection
func PrintDetected(w io.Writer, lang Language, dir, marker string) // on --project
func FooterLine(lang Language) (title, url string)           // for the watch footer
```

Names, links and the column layout stay unexported. `FooterLine` returns data, not text, because the watch footer has its own colours and link renderer. `selectProject` uses `ByKey`; the slug crosses `cmd/` as in D2.

- *Alternative:* one `Print(w, Options{Include, Exclude, Numbered})` with convenience wrappers, as first sketched (rejected because the ticket fixes one set, the prompt keeps fixed letter keys, and numbering would collide with the project numbers; it adds API with no caller).

### D4. The letter list shows each link inline

```text
  dtwiz cannot instrument these languages automatically.
  Select one to install the OTel Collector and follow its guide to instrument your app:
  [p]  PHP             https://dt-url.net/otel-php
  [c]  C++             https://dt-url.net/otel-cpp
  [r]  Ruby            https://dt-url.net/otel-ruby
  [u]  Rust            https://dt-url.net/otel-rust
  [e]  Elixir          https://dt-url.net/otel-elixir
  [l]  Erlang          https://dt-url.net/otel-erlang
  [o]  Other language  https://dt-url.net/otel-walkthroughs
```

The two heading lines use `display.ColorMuted`, as today. The order and keys stay as they are today, minus `g` and `n`.

The second heading line states what a selection does. Without it, a user who already sees the link cannot tell what a letter adds. The result is close to `[s]`: both install the collector without instrumentation; a letter adds the guide line before the preview and the footer link.

- *Alternative:* keep "guide shown after install" and show the link only after selection (rejected because the ticket asks to output the link, and the line costs no extra space).
- *Alternative:* a suffix such as `(collector only)` on every line (rejected because it repeats the same information seven times).

### D5. Links are printed as plain URLs

All guide links are printed as the visible URL text, without OSC 8 wrapping. Most terminals make a visible URL clickable, and the text is the same in TTY and non-TTY output, which keeps tests and logs simple. The watch footer keeps its existing `linkFn` rendering.

- *Alternative:* `display.Hyperlink(name, url)` (rejected because on a TTY it hides the URL behind the name, and with the URL as text its non-TTY fallback prints the URL twice).

### D6. Guide text is printed at selection time

`PrintSelected` output, printed right after the user's selection and before the preview:

```text
  dtwiz cannot instrument PHP automatically.
  Follow the instrumentation guide: https://dt-url.net/otel-php
```

For Other language:

```text
  Follow the OpenTelemetry instrumentation guides: https://dt-url.net/otel-walkthroughs
```

`PrintDetected` output for `--project`:

```text
  Rust project detected in ./rust-app (Cargo.toml).
  dtwiz cannot instrument Rust automatically.
  Follow the instrumentation guide: https://dt-url.net/otel-rust
```

The path is printed as the user passed it. The watch footer keeps its text (`Instrument your <name> app`, `Browse OTel instrumentation walkthroughs`).

- *Alternative:* footer only, as today (rejected because dry runs, cancelled installs and a missing platform token never reach the footer).

### D7. `--project` checks unsupported markers after the supported ones

`InstallOtelCollectorWithProject` calls `inferRuntimeFromPath` first, unchanged. Only when it returns `""` does it call `otelguide.DetectInDir`. A hit prints `PrintDetected`, sets the returned slug and leaves `plan` nil, so the rest of the flow is the same as a letter selection. A miss returns `fmt.Errorf("no project found in %s", projectPath)`.

Markers: `composer.json` PHP, `Gemfile` Ruby, `Cargo.toml` Rust, `mix.exs` Elixir, `rebar.config` Erlang. C++ has none: `CMakeLists.txt` and `.cpp` files also occur in native libraries of projects in other languages.

- *Alternative:* add the unsupported languages to `inferRuntimeFromPath` as runtimes (rejected because every `switch` on the runtime name, such as process matching and `createRuntimePlan`, would need a no-op case).

### D8. Go and .NET leave the catalog

The `g` and `n` entries, `activeManualLanguages()`, `otelLangNames` and `dotNetManualSlug` (in `dotnet_plan.go`, used only by `activeManualLanguages()`) are removed. `TestActiveManualLanguages_ExcludesGo` and `TestActiveManualLanguages_DotNetNotOffered` become one catalog test that `g` and `n` resolve to nothing.

- *Alternative:* keep them with a "hidden" flag (rejected because a filtered entry is the confusion this change removes).

### D9. Coordination with `add-analyze-projects-command`

That in-flight change adds `--runtime` to `install otel` and edits the same code: `InstallOtelCollectorWithProject` and `inferRuntimeFromPath` in `pkg/installer/otel/otel.go`, and the `install otel` command in `cmd/install.go`. Whichever change lands second resolves the conflict. Its artifacts are not edited by this change. Once both land:

- `--project <path>` without `--runtime` behaves as specified here.
- `--runtime` accepts only auto-instrumented runtimes, as specified there; an unsupported language is not a valid `--runtime` value.

- *Alternative:* add a note to that change's artifacts (rejected because the change belongs to someone else).

## Risks / Trade-offs

- [A short link points to the wrong page or stops working] → Task 1.1 verifies every redirect before implementation. `TestEntries_LinksAreShortLinks` checks that each link has the form `https://dt-url.net/otel-<slug>`. Redirect targets are not checked in CI. Accepted: a network test would fail without network access.
- [A Rails or Laravel app with `package.json` is treated as Node.js under `--project`] → Accepted. This is today's behavior, and the spec keeps it explicitly. The `--runtime` flag of `add-analyze-projects-command` gives a manual override.
- [`--project` on an unsupported language changes from exit 1 to exit 0] → Marked **BREAKING** in the proposal. `TestInstallOtelCollectorWithProject_UnsupportedMarker` covers the new outcome.
- [`--project` on a C++ directory says "no project found" although the user knows it is C++] → Accepted. A marker would misfire on native libraries; the prompt still offers `[c]`.

## Migration Plan

No data or config migration. Rollback is a revert of the change.

## Open Questions

None blocking.
