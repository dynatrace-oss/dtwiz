# Design

## Context

See proposal.md (Why) for the motivation. The current-state facts that shape the approach:

- `InstrumentationPlan` in `pkg/installer/otel/otel.go` has `Runtime()`, `PrintPlanSteps()` and `Execute() error`. Five types implement it: `GoInstrumentationPlan`, `DotnetInstrumentationPlan`, `PythonInstrumentationPlan`, `JavaInstrumentationPlan` and `NodeInstrumentationPlan`. No package outside `pkg/installer/otel` uses the interface. The tests of `pkg/installer/otel` call `.Execute()` 34 times.
- `Execute()` is called in four places: `InstallOtelCollectorWithProject` (`otel.go`), `installStandaloneRuntime` (`standalone_runtime.go`, behind `install otel-go` and `otel-dotnet`), `InstallOtelPython` (`python.go`) and `InstallOtelNode` (`nodejs.go`). `InstallOtelJava` (`java.go`) runs its plan through its own code.
- Go: `GoInstrumentationPlan.Execute` prints the manual steps through `printManualSteps()` (`golang_plan.go`), for a plan-level `ManualReason` and for services with `goMethodManual`. Services move down the ladder `goMethodOtelc` → `goMethodClientOnly` → `goMethodManual` during `buildServices`. `noInstrumentationError()` (`golang_telemetry.go`) returns an error only when automatic instrumentation was tried and failed completely.
- .NET: `DotnetInstrumentationPlan.Execute` prints the manual steps through `printManualSteps(whole bool)` (`dotnet_plan.go`) for a `ManualReason` and after launch for services with `!Instrumented`. `launchAndReport` returns an error when no service started.
- Both use `PrintProcessSummary` (`process.go`), which returns the names and PIDs of the processes that are alive after the settling time. A `ManagedProcess` has `Name`, `PID` and `LogName`. For Go, `LogName` is relative to the module (`.otel/go/logs/<name>.log`); for .NET, the logs are in `~/.opentelemetry/dotnet-logs` (`dotnet.DefaultLogDir`).
- `warnIfCollectorUnreachable(endpoint)` (`collector.go`) dials the endpoint and prints a three-line warning. It is called after `Execute()` by all standalone commands.
- In the bundled flow, `createRuntimePlan` returns `nil` for a Node.js or Python project without an entrypoint. `buildNodeInstrumentationPlan` and `buildPythonInstrumentationPlan` print the reason at that moment, before the preview, and the run installs only the collector.
- Standalone `install otel-python` and `install otel-node` with a `nil` plan stop before the confirmation (`ErrInstallCancelled` or an error). They never reach the summary.
- RUM: `rum.Detect` is the only call into `pkg/installer/otel/internal/rum` from outside. Its result is shown in the preview only. Nothing is injected after the confirmation.
- `cmd/install.go`: `install otel` calls `installer.WatchIngestOtelWithEvent(..., manualLang, ...)`. `install otel-go`, `otel-dotnet` and `otel-node` go through `finishStandaloneOtelInstall`, which calls `installer.WatchIngestWithEvent`. `otel-python` and `otel-java` still have their own copy of that tail. `cmd/setup.go` calls `WatchIngestOtelWithEvent` after `otel.InstallOtelCollector`.
- `WatchIngestOtelWithEvent` differs from `WatchIngestWithEvent` only in the `manualLang` option. The footer of `watchIngest` (`ingest_watch.go`) calls `renderManualLangFooter` before the QuickStart lines.
- `display` has `PrintSectionDivider()` (a muted line of `DividerLineLength` = 50 characters), `ColorOK`, `ColorWarning`, `ColorError` and `ColorMessage`. `fatih/color` turns colour off when stdout is not a terminal.
- `environment.FormatEnvExportLines` formats environment variables for the user's shell (PowerShell on Windows).

## Goals / Non-Goals

**Goals:**

- One builder collects the results of the whole run. The flows and the plans write to it; one printer renders it.
- The builder knows nothing about languages. A new runtime, or a new step such as RUM, uses the same calls.
- Only `pkg/installer/otel` can see the builder. `cmd/` and the watch get one small value.

**Non-Goals:**

- Self-monitoring for partial results. Deferred by the user; a follow-up change.
- Go and .NET guide links in `pkg/installer/internal/otelguide`. Their URLs stay constants in the plans and are passed as data (D3). A follow-up change can move them; the builder does not change then.
- Changing the preview or the `--dry-run` output. The summary is about what happened; never.
- A summary for standalone `otel-python` and `otel-node` runs that stop before the confirmation. Nothing is executed there; never.
- RUM tag injection. dtwiz does not inject today; a separate change.
- A footer reminder for `dtwiz install demo`. `InstallDemo` calls `InstallOtelCollectorWithProject` and so prints the summary once the Python plan records entries (phase 2), but it discards the returned value: the demo app needs no manual steps; never.

## Decisions

### D1. The builder lives in `pkg/installer/otel/internal/report`

```text
cmd/install.go, cmd/setup.go        (pass installer.PendingSteps through)
        |
        v
pkg/installer/otel  --------------------------------+
  InstallOtelCollector*, installStandaloneRuntime,  |
  InstallOtelPython/Node/Java                       |
  plans: Execute(r *report.Report)                  |
        |                                           |
        v                                           v
pkg/installer/otel/internal/report       pkg/installer (PendingSteps, ingest_watch.go)
        |                                           ^
        +------------- imports ---------------------+
```

Files: `report.go` (type `Report`, entries, `New`, the record methods), `detail.go` (detail constructors), `print.go` (`Print`), `pending.go` (`PendingSteps`).

- *Alternative:* `pkg/installer/internal/report` (rejected because only `pkg/installer/otel` writes to the builder; with D8 the watch needs no import, so the narrower scope is possible).
- *Alternative:* a public package (rejected because the user asked to expose only the minimum; `cmd/` never reads entries).

### D2. Four kinds of entries, in two parts

```go
package report

type Report struct{ /* unexported: mu sync.Mutex, entries []entry */ }

func New() *Report

func (r *Report) Done(subject, result string)
func (r *Report) Partial(subject, result string, details ...Detail)
func (r *Report) Failed(subject, result string)
func (r *Report) Todo(subject, text string, details ...Detail)

func (r *Report) SetCollector(result string)   // the collector "ok" entry, always listed first
func (r *Report) HasInstrumentation() bool      // any entry other than the collector entry
func (r *Report) Print(w io.Writer)
func (r *Report) PendingSteps() installer.PendingSteps
```

`Done`, `Partial` and `Failed` go under `What dtwiz did`; `Todo` goes under `What you still need to do`. A failed service that the user can fix gets a `Failed` entry and a `Todo` (spec `otel-install-summary` "A failed service gets a step when the user can fix it"); the caller records both. Entries keep the order in which they are recorded, except the collector entry, which is printed first.

- *Alternative:* a `Partial` step under "still to do" (rejected by the user: a partial service sends data, so it is not a step required for data to flow).
- *Alternative:* one generic `Add(kind, ...)` (rejected because four named methods make each call site read as what it records).

### D3. Details are data with fixed labels

```go
type Detail struct{ /* unexported: kind, value, env map */ }

func Guide(url string) Detail                // "Guide: <url>"
func Env(vars map[string]string) Detail      // "Set these environment variables:" + one line per variable
func File(path string) Detail                // "File: <path>"
func Log(path string) Detail                 // "Log: <path>"
func Run(command string) Detail              // "Run: <command>"
func Note(text string) Detail                // "<text>", for example "reports: build failed"
```

The caller passes the URL, so the builder has no link table. The Go and .NET plans pass `goWalkthrough` and `dotNetWalkthrough`. `Env` uses `environment.FormatEnvExportLines`, so Windows gets the PowerShell format.

- *Alternative:* a link catalog inside the builder (rejected because it duplicates `otelguide`, which the archived change made the single catalog of unsupported languages).
- *Alternative:* free text only (rejected because the footer needs the guide links as data, see D8).

### D4. `Execute` takes the builder, for all five plans

```go
type InstrumentationPlan interface {
 Runtime() string
 PrintPlanSteps()
 Execute(r *report.Report) error
}
```

Each plan records its results in `r` and no longer prints its manual steps. Progress lines (`Building <name>... done.`, the fallback note, the process summary, `Failed to start <name>`) stay in the run output. The method is exported but its parameter type is internal; that is fine because no package outside `pkg/installer/otel` calls it.

- *Alternative:* a temporary optional interface for Go and .NET only (rejected by the user: the extra diff of the signature change is mechanical and leaves no temporary code for phase 2).
- *Alternative:* `Execute()` returns a result struct (rejected because the plans then need a second data model for the same facts and the flow must translate it).

### D5. The flow owns the builder and prints it once

Each flow function creates the builder, records the collector, calls `Execute(r)`, and prints:

```text
r := report.New()
collector step   --> r.SetCollector("running on port 4318")       (bundled)
                     or found / Todo                             (standalone, D6)
plan == nil      --> recordMissingPlan(r, proj)                  (bundled, phase 2, D7)
err := plan.Execute(r)
rum manual mode  --> r.Todo("RUM", ...)                          (phase 2, D11)
if r.HasInstrumentation() { r.Print(os.Stdout) }
return r.PendingSteps(), err
```

The summary prints only when `HasInstrumentation()` is true. This one rule covers every "no summary" case of the spec: dry run, decline and skip return before the builder is used; a letter selection and `[s]` add only the collector entry, because RUM is recorded only when a plan ran (D11); a collector failure returns before `Execute`. In phase 1, Python, Java and Node.js ignore `r`, so they produce no entries and no summary; phase 2 removes nothing.

When `Execute` returns an error, the flow prints the summary first and then returns the error, so the error message follows the summary.

- *Alternative:* the plan prints the summary (rejected because the collector and RUM entries are outside the plan).
- *Alternative:* print the summary in `cmd/` (rejected because `cmd/` cannot import the internal builder, and the standalone and bundled paths would duplicate the call).

### D6. The collector entry comes from the flow

The bundled flow records `SetCollector(fmt.Sprintf("running on port %d", cp.httpPort))` after `executeCollectorPlanFn` succeeds. The standalone flows replace `warnIfCollectorUnreachable` with a probe that returns the result:

```go
// collector.go
func collectorReachable(endpoint string) (host string, ok bool)
```

When reachable: `SetCollector("found on port <port>")`. When not: `Todo("OTel Collector", "nothing listens on 127.0.0.1:<port>", Run("dtwiz install otel-collector"))`. The probe runs after `Execute`, as the warning does today. `warnIfCollectorUnreachable` is removed when its last caller moves (phase 2).

User-facing strings:

```text
ok       OTel Collector: running on port 4318
ok       OTel Collector: found on port 4318
1. OTel Collector: nothing listens on 127.0.0.1:4318
   Run: dtwiz install otel-collector
```

- *Alternative:* keep the warning next to the summary (rejected by the user: without a collector no data flows, so it is a step).

### D7. A missing plan in the bundled flow is a step (phase 2)

```go
// otel.go
func recordMissingPlan(r *report.Report, proj detectedProject)
```

It maps the runtime of the selected project to a step. The messages that the builders print before the preview stay, because the preview does not change.

```text
1. ./storefront: instrument the application by hand: no supported entrypoint or framework found
   Guide: https://docs.dynatrace.com/docs/ingest-from/opentelemetry/walkthroughs/nodejs
1. ./reports: add an entrypoint (main.py, app.py, run.py, server.py, manage.py, wsgi.py, asgi.py or [project.scripts] in pyproject.toml) and run dtwiz again
```

The Node.js URL is the one `buildNodeInstrumentationPlan` uses today. The Python step has no guide link, as today.

- *Alternative:* the builders return a reason with the `nil` plan (rejected because it changes `createRuntimePlan` and its callers for two fixed messages).

### D8. `installer.PendingSteps` carries the footer data through `cmd/`

```go
// pkg/installer/pending_steps.go
package installer

// PendingSteps is what the watch footer needs to remind the user of the steps
// that the install summary listed. The zero value means nothing is pending.
type PendingSteps struct {
 count int
 links []string // guide links of the steps, without duplicates, in summary order
}

func NewPendingSteps(count int, links []string) PendingSteps
```

The fields are unexported, so only `pkg/installer` reads them. `report.Report.PendingSteps()` builds the value. There is no import cycle: `report` imports `installer`, and `installer` does not import `otel`.

Signatures:

| Function | Before | After |
| --- | --- | --- |
| `otel.InstallOtelCollector`, `otel.InstallOtelCollectorWithProject` | `(string, error)` | `(string, installer.PendingSteps, error)` |
| `otel.InstallOtelGo`, `otel.InstallOtelDotnet` | `error` | `(installer.PendingSteps, error)` |
| `otel.InstallOtelPython`, `otel.InstallOtelNode`, `otel.InstallOtelJava` (phase 2) | `error` | `(installer.PendingSteps, error)` |
| `installer.WatchIngestOtelWithEvent` | `(envURL, pToken, fromClause, manualLang string, onSnapshot, onComplete)` | adds `pending installer.PendingSteps` after `manualLang` |
| `cmd.finishStandaloneOtelInstall` | `(cmd, envURL, platformTok string, installErr error)` | adds `pending installer.PendingSteps` before `installErr` and calls `WatchIngestOtelWithEvent` with an empty slug |

- *Alternative:* one result struct for slug and pending steps (rejected because it changes the slug path of the archived change for little gain).
- *Alternative:* a new parameter on `WatchIngestWithEvent` (rejected because it has many callers outside OpenTelemetry).
- *Alternative:* exported fields (rejected because `cmd/` only passes the value on).

### D9. The footer reminder has a fixed budget of two lines

`renderPendingStepsFooter(buf, pending, highlight, linkFn)` in `ingest_watch.go`, called next to `renderManualLangFooter`, before the QuickStart lines. It writes nothing for the zero value. The two never show together: a letter selection has no plan, so its summary has no steps.

```text
 👉 1 step still needs you, see "What you still need to do" above
    → https://dt-url.net/otel-go
 👉 3 steps still need you, see "What you still need to do" above
    → https://dt-url.net/otel-go (+1 more above)
```

The second line is left out when no step has a guide link. The link uses `linkFn`, as the language footer does.

- *Alternative:* repeat all steps in the footer (rejected by the user: it pushes the watch data out of the view).
- *Alternative:* only the count (rejected by the user: the link is useful right there).

### D10. The block is an open list with fixed indents

```text
  ──────────────────────────────────────────────────
  What dtwiz did
    ok       OTel Collector: running on port 4318
    ok       api: instrumented and launched (PID 4711)
    partial  worker: launched (PID 4712), traces outgoing HTTP calls only
             Guide: https://dt-url.net/otel-go
    failed   reports: build failed

  What you still need to do
    1. ./shop: instrument these services by hand
       reports: build failed
       Guide: https://dt-url.net/otel-go
       Set these environment variables:
         export OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318
         export OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf
  ──────────────────────────────────────────────────
```

- Dividers: `display.PrintSectionDivider` style, written to `w`.
- Headings `What dtwiz did` and `What you still need to do` in `display.ColorMessage`.
- Labels padded to nine columns: `ok` in `ColorOK`, `partial` in `ColorWarning`, `failed` in `ColorError`. Steps are numbered `1.`, `2.`, ...
- Details of an entry are indented to the start of its text (13 spaces for entries, 7 for steps); environment lines 2 more.
- No right border and no width calculation. Colour comes from `fatih/color`, which is off without a TTY. URLs are plain text.

- *Alternative:* aligned subject column (rejected by the user: a long subject such as a project path pushes every line to the right).
- *Alternative:* `display.PrintInfoBox` (rejected because its fixed width of 97 breaks with long paths and environment lines).

### D11. How each source maps to entries

| Source | Entry |
| --- | --- |
| Go service launched with otelc | `Done("<svc>", "instrumented and launched (PID <n>)")` |
| Go service launched client-only | `Partial("<svc>", "launched (PID <n>), traces outgoing HTTP calls only", Guide(goWalkthrough))` |
| Go service with build failure on every method | `Failed("<svc>", "build failed")` and `Note` in the project step |
| Go services with `goMethodManual` (pre-flight, reason) | `Note("<svc>: <reason>")` in the project step |
| Go or .NET project step, some services | `Todo("<project>", "instrument these services by hand", Note..., Guide(...), Env(...))` |
| Go or .NET plan with `ManualReason` | `Todo("<project>", "instrument the application by hand: <reason>", Guide(...), Env(...))` |
| .NET service launched | `Done("<svc>", "instrumented and launched (PID <n>)")` |
| .NET service skipped (`!Instrumented`) or `BuildFailed` | `Note` in the project step; `BuildFailed` also `Failed("<svc>", "build failed")` |
| Any launched process that exits at start-up | `Failed("<svc>", "failed to start")` and `Todo("<svc>", "check the log, fix the cause and run the command again", Log(<absolute path>))` |
| Python, Java, Node.js process alive (phase 2) | `Done("<svc>", "instrumented and launched (PID <n>)")` |
| RUM manual mode, `Experimental` on, a plan ran (phase 2) | `Todo("RUM", "add the RUM JavaScript tag to your HTML pages", File(<target>))`, `File` only when a target is known |

Services that are only skipped or left to manual steps get no `What dtwiz did` entry; they appear as a `Note` in the project step. Entries keep the order in which the results occur, so Go build failures come before launches. RUM is recorded only when a plan ran, so a letter or `[s]` selection never gets a summary because of RUM. The Go project step uses `p.EnvVars`, the .NET step `p.ManualEnvVars`, as the current `printManualSteps` functions do. A Go log path is joined with the module directory to make it absolute.

- *Alternative:* one step per service (rejected because the environment block and the guide would repeat for every service).

### D12. The builder is safe for concurrent use

All record methods and `Print` lock a `sync.Mutex`. The plans record from one goroutine today; the lock costs a few lines and keeps the builder correct if a build step runs in parallel later.

- *Alternative:* no lock until a concurrent caller exists (rejected by the user: small change, and a data race would be silent).

### D13. Two phases in one change

Phase 1: the builder, the printer, `PendingSteps`, the footer, the `Execute(r)` signature for all plans, Go and .NET entries, and the collector entry of the bundled flow and of `otel-go` and `otel-dotnet`. Phase 2: Python, Java and Node.js entries, the collector entry of `otel-python`, `otel-node` and `otel-java`, the missing-plan step (D7), RUM (D11), and moving `otel-python` and `otel-java` to `finishStandaloneOtelInstall`. The phases are reviewed and implemented separately and can ship as separate PRs. The change is archived after phase 2.

- *Alternative:* one change per phase, as the project rules suggest (rejected by the user: the design is shared, and keeping one change keeps it in one place).

### D14. Coordination with `add-analyze-projects-command`

That in-flight change adds `--runtime` to `install otel` and edits `cmd/install.go` and the `--project` path of `InstallOtelCollectorWithProject` in `pkg/installer/otel/otel.go`. This change edits the return values of the same function and the `install otel` handler. Whichever change lands second resolves the conflict. Its artifacts are not edited by this change. Once both land, `--runtime` selects the plan as specified there, and the summary and the footer reminder behave as specified here for whatever plan runs.

- *Alternative:* add a note to that change's artifacts (rejected because the change belongs to someone else).

## Risks / Trade-offs

- [The summary is long for a project with many manual services and pushes the start of the watch down] → Accepted. The summary prints once, above the watch; the watch keeps its own fixed footer budget (D9).
- [A plan records an entry twice, for example a failed service once as `Failed` and once as a launched `Done`] → `TestGoExecute_RecordsEachServiceOnce` and `TestDotnetExecute_RecordsEachServiceOnce` assert exactly one `What dtwiz did` entry for each service that was built or launched, and none for services that were only skipped or left to manual steps.
- [Manual steps disappear from the run output, so a scripted user who greps for "For manual instrumentation follow:" finds nothing] → Accepted. The output text is not a contract; the summary carries the same content.
- [The signature change of `Execute` breaks a test fake or a call that the search missed] → The compiler finds every call site; tasks group 2 is a refactor-only group so a broken build shows before any behavior changes.
- [Collector probe after `Execute` races with a collector that is still starting] → Accepted. Same timing as the current warning.

## Migration Plan

No data or config migration. Phase 1 and phase 2 can be released separately; each leaves the CLI consistent. Rollback is a revert of the phase.

## Open Questions

None blocking.
