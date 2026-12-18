# Design

## Context

See proposal.md (Why) for the motivation. The current-state facts that shape the approach:

- `InstrumentationPlan` in `pkg/installer/otel/otel.go` has `Runtime()`, `PrintPlanSteps()` and `Execute() error`. Five types implement it: `GoInstrumentationPlan`, `DotnetInstrumentationPlan`, `PythonInstrumentationPlan`, `JavaInstrumentationPlan` and `NodeInstrumentationPlan`. Four call sites call `Execute()`: `InstallOtelCollectorWithProject` (`otel.go`), `installStandaloneRuntime` (`standalone_runtime.go`), `InstallOtelPython` (`python.go`) and `InstallOtelNode` (`nodejs.go`). The tests of `pkg/installer/otel` call `.Execute()` 34 times.
- `InstallOtelCollectorWithProject` returns `(manualLang string, err error)`. The slug comes from `selectProject` (a letter of the unsupported-language list) or from `otelguide.DetectInDir` (a `--project` directory with a marker such as `composer.json`). `InstallOtelCollector` (used by `cmd/setup.go`) wraps it. `InstallDemo` (`demo.go`) calls it and discards the slug.
- `cmd/install.go`: `install otel` passes the slug to `watchIngestOtelFn` (`installer.WatchIngestOtelWithEvent`). `install otel-go`, `otel-dotnet` and `otel-node` end in `finishStandaloneOtelInstall`, which calls `watchIngestFn` (`installer.WatchIngestWithEvent`) and so has no footer input. `watchIngestFn` has no other caller. `install otel-python` and `otel-java` have their own tails. `cmd/setup.go` keeps the slug in `otelManualLang` and passes it to `WatchIngestOtelWithEvent`.
- `pkg/installer/ingest_watch.go`: `watchOptions.manualLang` reaches `renderManualLangFooter`, which calls `otelguide.BySlug` and `otelguide.FooterLine` and writes two lines before the QuickStart lines. So `installer` imports `pkg/installer/internal/otelguide` today.
- `otelguide` (`catalog.go`) holds the unsupported languages and "Other language". `ByKey`, `BySlug`, `Entries`, `PrintMenu` and `DetectInDir` iterate over `catalog`. `FooterLine` lives in `print.go`.
- Go (`golang_plan.go`): services move from `goMethodOtelc` to `goMethodClientOnly` to `goMethodManual` during `buildServices`. A plan-level `ManualReason` (for example "no Go toolchain was found on PATH") makes `Execute` print the manual steps and return nil. `launchServices` returns an error when no service started. The walkthrough URL is the constant `goWalkthrough`.
- .NET (`dotnet_plan.go`): a plan-level `ManualReason` makes `Execute` print the manual steps and return nil. After launch, `anySkipped()` is true when a service has `!Instrumented`. `launchAndReport` returns an error when no service started. The walkthrough URL is the constant `dotNetWalkthrough`.
- Python (`python.go`, `python_packages.go`): `ensureFrameworkInstrumentations` returns nil with a warning when it cannot query the needed packages, or when packages are still missing after `pip install`. The services then run without framework spans. A failed `pip install` returns an error. `InstallOtelPython` (behind `install otel-python`) calls `plan.Execute()` itself and returns `ErrInstallCancelled` when no plan is found.
- Java (`java.go`, `java_multimodule.go`): `executeMultiModule` skips a submodule without a runnable entrypoint and continues; it returns an error only when no service started. `JavaInstrumentationPlan.Execute` calls it for multi-module projects; `InstallOtelJava` (behind `install otel-java`) calls it directly and launches single-module projects with its own code. All other Java degraded cases (no build tool, no entrypoint) return an error.
- Node.js (`nodejs.go`): `NodeInstrumentationPlan.Execute` returns an error for every failure; it has no degraded result without an error. `InstallOtelNode` returns an error or nil without a plan.
- `createRuntimePlan` (`otel.go`) returns nil for a Python or Node.js project without an entrypoint; the builders print the reason. `InstallOtelCollectorWithProject` then installs only the collector: with `--project` at once, in the interactive loop after the user answers no to "Select another project?".
- `dt-url.net/otel-python`, `otel-java`, `otel-nodejs` and `otel-node` redirect to a 404 page (checked with `curl` on 2026-12-17); `otel-go` and `otel-dotnet` redirect to their walkthroughs.

## Goals / Non-Goals

**Goals:**

- One footer path for every follow-up link: unsupported languages and runtimes that need manual work.
- The footer knows nothing about languages or runtimes.
- Each plan decides on its own whether it leaves work for the user. The compiler makes every plan answer.

**Non-Goals:**

- Follow-ups for runs that end with an error (Java without a build tool, failed `pip install`, services that do not start). No watch starts after an error, and the inline output stays visible; never.
- A follow-up for `install otel-node` and for standalone `otel-python` without an entrypoint. The first has no degraded result without an error; the second stops before the confirmation; never.
- A summary of all results of the run. The footer link brings the guide back into view, and the run output already gives the details; never in this change.
- A footer when every Go service fails to build. The install fails, no watch starts, so the inline link stays visible; never.

## Decisions

### D1. `FollowUp` lives in the `installer` root

```text
cmd/install.go, cmd/setup.go      (pass installer.FollowUp through)
        |
        v
pkg/installer/otel ------------------> pkg/installer/internal/otelguide
  plans: Execute() (FollowUp, error)          |  Language.FollowUp(), RuntimeFollowUp()
        |                                      |
        v                                      v
pkg/installer  (followup.go, ingest_watch.go: renders a FollowUp)
```

New file `pkg/installer/followup.go`:

```go
// FollowUp is a call to action in the post-install watch footer. It points
// the user to a guide for steps that dtwiz could not do automatically.
// The zero value means that there is nothing to show.
type FollowUp struct {
    Title string // the call to action, for example "Instrument your PHP app"
    URL   string // the guide link
}

func (followUp FollowUp) IsZero() bool
```

- _Alternative:_ the type in `otelguide` (rejected because `otelguide` is internal, so the test fakes in `cmd/` cannot name it in their signatures).
- _Alternative:_ the type in `pkg/installer/otel` (rejected because `installer` cannot import `otel`, which imports `installer`).

### D2. `Execute` returns the follow-up, for all five plans

```go
type InstrumentationPlan interface {
    Runtime() string
    PrintPlanSteps()
    Execute() (installer.FollowUp, error)
}
```

Python, Java and Node.js return `installer.FollowUp{}`. The call sites in `python.go` and `nodejs.go` discard the value.

- _Alternative:_ an optional interface `interface{ FollowUp() installer.FollowUp }` that only Go and .NET implement (rejected by the user: it is extra code next to the interface, and the compiler does not make a new plan answer).
- _Alternative:_ a collector of all results that also prints a summary (rejected because its scope is much larger than a footer link).

### D3. The footer renders only a `FollowUp`

`watchOptions.manualLang string` becomes `followUp FollowUp`. `renderManualLangFooter` becomes:

```go
// ingest_watch.go
func renderFollowUpFooter(buf *strings.Builder, followUp FollowUp,
    highlight *color.Color, linkFn func(string, string) string)

func WatchIngestOtelWithEvent(envURL, pToken, fromClause string, followUp FollowUp,
    onSnapshot, onComplete func(WatchSessionResult))
```

It writes nothing for the zero value. Otherwise it writes the line `👉 <Title>` and below it the indented line `→ <URL>` (the URL through `linkFn`), before the QuickStart lines, as today. `ingest_watch.go` drops its `otelguide` import, so `otelguide` can import `installer` without a cycle.

- _Alternative:_ keep the slug and add the Go and .NET slugs to `BySlug` (rejected because the footer then needs to know which slugs are runtimes, and `BySlug` also serves the project prompt).

### D4. `otelguide` holds the runtime guides apart from the catalog

```go
// catalog.go
const (
    SlugGo     = "go"
    SlugDotnet = "dotnet"
    SlugPython = "python"
    SlugJava   = "java"
    SlugNodejs = "nodejs"
)

// runtimeGuides are languages that dtwiz instruments automatically. They
// are not in the project prompt and have no markers.
var runtimeGuides = []Language{
    {name: "Go", slug: SlugGo},
    {name: ".NET", slug: SlugDotnet},
    // TODO: replace guideURL with the dt-url.net short link once it exists.
    {name: "Python", slug: SlugPython, guideURL: "https://docs.dynatrace.com/docs/ingest-from/opentelemetry/walkthroughs/python/python-auto"},
    // TODO: ...
    {name: "Java", slug: SlugJava, guideURL: "https://docs.dynatrace.com/docs/ingest-from/opentelemetry/walkthroughs/java/java-auto"},
    // TODO: ...
    {name: "Node.js", slug: SlugNodejs, guideURL: "https://docs.dynatrace.com/docs/ingest-from/opentelemetry/walkthroughs/nodejs"},
}
```

`Language` gets an unexported `guideURL` field. When it is set, `url()` returns it instead of the short link. Only the three entries above set it, each with a `TODO` comment so that it can be found and replaced.

```go
// followup.go (new)
func (lang Language) FollowUp() installer.FollowUp // replaces FooterLine in print.go
func RuntimeFollowUp(slug string) installer.FollowUp // panics on an unknown slug
```

`runtimeGuides` is a separate slice, so `ByKey`, `BySlug`, `Entries`, `PrintMenu` and `DetectInDir` do not see it (spec `otel-manual-instrumentation-guidance` "Auto-instrumented languages are not offered" stays true). `RuntimeFollowUp` panics on an unknown slug, because only the constants reach it and no user input does. `goWalkthrough` and `dotNetWalkthrough` are removed; `printManualSteps` of both plans takes the URL from `RuntimeFollowUp(...).URL`.

- _Alternative:_ `GoFollowUp()` and `DotnetFollowUp()` without a parameter (rejected by the user: the slug version agrees with `BySlug`, and no user input reaches it).
- _Alternative:_ keep the URL constants in the plans (rejected because all `dt-url.net/otel-*` links then have two sources).
- _Alternative:_ use `dt-url.net/otel-python`, `otel-java` and `otel-nodejs` now (rejected by the user: they redirect to a 404 page until they are registered).

### D5. One fixed title per runtime

User-facing strings:

```text
 👉 Finish instrumenting your Go app
    → https://dt-url.net/otel-go
 👉 Finish instrumenting your .NET app
    → https://dt-url.net/otel-dotnet
 👉 Finish instrumenting your Python app
    → https://docs.dynatrace.com/docs/ingest-from/opentelemetry/walkthroughs/python/python-auto
 👉 Finish instrumenting your Java app
    → https://docs.dynatrace.com/docs/ingest-from/opentelemetry/walkthroughs/java/java-auto
 👉 Finish instrumenting your Node.js app
    → https://docs.dynatrace.com/docs/ingest-from/opentelemetry/walkthroughs/nodejs
```

The title is correct for every degraded state: nothing, some or most of the services instrumented. The unsupported-language titles (`Instrument your <Language> app`, `Browse OTel instrumentation walkthroughs`) do not change.

- _Alternative:_ a title per state with the service names, for example `Instrument these Go services manually: api, worker` (rejected by the user: the line gets long, and the run output already names the services).
- _Alternative:_ `Complete the instrumentation of your Go app` (rejected because it is wrong when nothing is instrumented).

### D6. When a plan reports a follow-up

A plan returns a follow-up only together with a nil error:

| Plan    | Follow-up when                                                                                   |
| ------- | ------------------------------------------------------------------------------------------------ |
| Go      | `ManualReason != ""`, or at least one service ends with `goMethodManual` or `goMethodClientOnly` |
| .NET    | `ManualReason != ""`, or `anySkipped()` after launch                                             |
| Python  | the framework instrumentations are not complete                                                  |
| Java    | a multi-module submodule was skipped                                                             |
| Node.js | never                                                                                            |

```go
// golang_plan.go
func (p *GoInstrumentationPlan) needsManualWork() bool

// python_packages.go: complete is false when the needed packages cannot be
// queried or are still missing after the install; the warnings stay.
func ensureFrameworkInstrumentations(pythonBin string, pip *pipCommand) (complete bool, err error)

// java_multimodule.go: skipped counts submodules without a runnable entrypoint.
func (p *JavaInstrumentationPlan) executeMultiModule() (skipped int, err error)
```

When `Execute` returns an error (interrupted, no service started, .NET install failed), the follow-up is zero. No watch starts after an error, so a follow-up there would never be shown.

- _Alternative:_ a follow-up next to an error (rejected because no caller shows it).

### D7. Every OpenTelemetry watch entry point passes the follow-up

| Function                                                                   | Before                                                | After                                                  |
| -------------------------------------------------------------------------- | ----------------------------------------------------- | ------------------------------------------------------ |
| `otel.InstallOtelCollector`, `otel.InstallOtelCollectorWithProject`        | `(string, error)`                                     | `(installer.FollowUp, error)`                          |
| `otel.InstallOtelGo`, `otel.InstallOtelDotnet`, `installStandaloneRuntime` | `error`                                               | `(installer.FollowUp, error)`                          |
| `otel.InstallOtelPython`, `otel.InstallOtelJava`                           | `error`                                               | `(installer.FollowUp, error)`                          |
| `installer.WatchIngestOtelWithEvent`                                       | `manualLang string`                                   | `followUp installer.FollowUp`                          |
| `cmd.finishStandaloneOtelInstall`                                          | `(cmd, envURL, platformTok string, installErr error)` | adds `followUp installer.FollowUp` before `installErr` |

`InstallOtelCollectorWithProject` sets the follow-up from `guide.FollowUp()` for a selected or detected unsupported language, and from `plan.Execute()` when a plan ran. `finishStandaloneOtelInstall` calls `watchIngestOtelFn`; `watchIngestFn` is removed. `install otel-python` and `otel-java` move from their own tails to `finishStandaloneOtelInstall`. `InstallOtelJava` returns the Java follow-up when its multi-module path skipped a submodule. `install otel-node` passes `installer.FollowUp{}`. `cmd/setup.go` keeps an `otelFollowUp installer.FollowUp`. `InstallDemo` discards the value.

- _Alternative:_ a new parameter on `WatchIngestWithEvent` (rejected because it has many callers outside OpenTelemetry).
- _Alternative:_ keep the own tails of `install otel-python` and `otel-java` and pass the follow-up there (rejected because the tails are copies of `finishStandaloneOtelInstall`).
- _Alternative:_ change `InstallOtelNode` too (rejected because it has no producer, so the signature would always return zero).

### D8. Coordination with `add-analyze-projects-command`

That in-flight change adds a runtime argument to `InstallOtelCollectorWithProject` in `pkg/installer/otel/otel.go` and adds `--runtime` to `install otel` in `cmd/install.go`. This change edits the return value of the same function and the same command handler. Whichever change lands second resolves the conflict. Its artifacts are not edited by this change. Once both land, `--runtime` selects the plan as specified there, and the footer behaves as specified here for whatever plan runs.

- _Alternative:_ add a note to that change's artifacts (rejected because that change belongs to someone else).

### D9. The flow reports a follow-up for a project without a plan

A Python or Node.js project without an entrypoint gets no plan, so no plan can report. `InstallOtelCollectorWithProject` sets the follow-up itself when the selected project ends without a plan:

```go
// otel.go
// runtimeFollowUpSlugs maps the runtimes whose plan builders can return nil
// for a project without an entrypoint to their guide.
var runtimeFollowUpSlugs = map[string]string{"Python": otelguide.SlugPython, "Node.js": otelguide.SlugNodejs}

// missingPlanFollowUp returns the follow-up for a selected project that got
// no plan; zero for runtimes that are not in runtimeFollowUpSlugs.
func missingPlanFollowUp(runtimeName string) installer.FollowUp
```

It is called in the `--project` branch when `createRuntimePlanFn` returns nil, and in the interactive loop when the user answers no to "Select another project?". Dry run and decline return a zero follow-up as before, so the value set before the confirmation is never shown without a real install.

- _Alternative:_ the plan builders return a reason with the nil plan (rejected because it changes `createRuntimePlan` and all its callers for two cases).
- _Alternative:_ no follow-up for a project without a plan (rejected because the reason is printed before the preview and is out of view when the watch starts).

## Risks / Trade-offs

- [`RuntimeFollowUp` panics when a new runtime calls it with a slug that has no entry] → `TestRuntimeFollowUp_KnownSlugs` covers all five slugs; callers use the constants only.
- [The Python, Java and Node.js walkthrough URLs move when the documentation changes] → Each URL has a `TODO` comment in `catalog.go`; the proposal lists the switch to short links as a follow-up.
- [A Python run with incomplete framework instrumentations shows "Finish instrumenting", although data flows] → Accepted. Framework spans are missing, so the guide is the next step.
- [The signature change of `Execute` misses a call site or a test fake] → The compiler finds every call site; tasks group 1 is a refactor-only group, so a broken build shows before any behavior changes.
- [The footer gets two more lines and pushes the watch data down] → Accepted. The unsupported-language footer has the same size, and the two never show together: a letter selection runs no plan.
- [A Go project with only client-only services shows "Finish instrumenting", although data flows] → Accepted. Incoming requests are not traced, so the guide is still the next step.

## Migration Plan

No data or config migration. Rollback is a revert of the change.

## Open Questions

None blocking.
