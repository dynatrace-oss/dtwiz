# Proposal

## Why

When dtwiz can instrument an application only in part, the user loses the link to the guide that explains the remaining steps:

- The Go plan finds out during the build that a service gets client-only instrumentation (outgoing HTTP calls only) or must be instrumented by hand. The .NET plan skips services that it cannot instrument. Both plans print the reason and the walkthrough link in the middle of the build and launch output (`printManualSteps` in `pkg/installer/otel/golang_plan.go` and `pkg/installer/otel/dotnet_plan.go`).
- The Python plan launches the services without framework instrumentations when it cannot detect or install them, and prints only a warning (`ensureFrameworkInstrumentations` in `pkg/installer/otel/python_packages.go`). A Java multi-module project skips submodules without a runnable entrypoint (`executeMultiModule` in `pkg/installer/otel/java_multimodule.go`).
- In `dtwiz setup` and `dtwiz install otel`, a Python or Node.js project without an entrypoint gets no plan. dtwiz prints the reason before the preview and installs only the collector.
- The post-install watch starts right after that output and repaints the screen, so the link goes out of view. The watch footer repeats a guide link only for a language that the user selected from the unsupported-language list.

The root cause: `InstrumentationPlan.Execute()` returns only an error, so a plan cannot tell the caller that work is left for the user, the flow forgets a project that got no plan, and the footer accepts only the slug of an unsupported language.

## What Changes

- After a confirmed run of `dtwiz setup`, `dtwiz install otel` or a standalone `dtwiz install otel-<language>` command, the post-install watch footer shows a call to action with the guide link of the runtime when the run left work for the user:
  - Go: the whole project is handled with manual steps, or at least one service is manual or has client-only instrumentation. Footer: `Finish instrumenting your Go app` with `https://dt-url.net/otel-go`.
  - .NET: the whole project is handled with manual steps, or at least one service is not instrumented automatically. Footer: `Finish instrumenting your .NET app` with `https://dt-url.net/otel-dotnet`.
  - Python: the services run without framework instrumentations, because dtwiz could not detect or install them (`setup`, `install otel`, `install otel-python`); or, in `setup` and `install otel`, the selected project has no entrypoint. Footer: `Finish instrumenting your Python app`, with `https://docs.dynatrace.com/latest/ingest/opentelemetry/walkthroughs/python-auto`.
  - Java: a submodule of a multi-module project was skipped because it has no runnable entrypoint (`setup`, `install otel`, `install otel-java`). Footer: `Finish instrumenting your Java app`, with `https://docs.dynatrace.com/latest/ingest/opentelemetry/walkthroughs/java-auto`.
  - Node.js: in `setup` and `install otel`, the selected project has no entrypoint and no supported framework. Footer: `Finish instrumenting your Node.js app`, with `https://docs.dynatrace.com/latest/ingest/opentelemetry/walkthroughs/nodejs`.
- The `dt-url.net` short links for Python, Java and Node.js do not exist yet (checked on 2026-12-17: they redirect to a 404 page). These follow-ups use the `docs.dynatrace.com` walkthrough URLs, marked with a `TODO` in the code to switch to short links later.
- The call to action has one fixed title per runtime. The service names and reasons stay in the run output before the watch.
- A selected unsupported language uses the same footer path. Its footer text and link do not change.
- The inline manual steps and the inline Go client-only line stay as they are.
- A Node.js project without an entrypoint is reported as `No Node.js entrypoint found in <path>.`, with what dtwiz looked for and what to do. The old text called it an unsupported runtime, although dtwiz does not detect other JavaScript runtimes.
- Exit codes do not change. When a run ends with an error (for example every Go service fails to build, or a Java build tool is missing), no watch starts, and the inline output stays visible.
- `install otel-python` and `install otel-java` end in the same shared tail as the other standalone commands, so their watch can show the follow-up.
- No breaking changes.
- Not in scope: follow-ups for runs that end with an error, for `install otel-node` (it has no degraded result without an error), and for standalone `otel-python` runs without an entrypoint (they stop before the confirmation); changes to the preview or the `--dry-run` output.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `otel-manual-instrumentation-guidance`: the watch footer also shows the guide of the runtime when a Go, .NET, Python, Java or Node.js run leaves manual work, after `setup`, `install otel` and the standalone `install otel-<language>` commands.
- `dotnet-instrumentation-plan`: the walkthrough link is shown once in the run output and is repeated in the watch footer, instead of only once in the flow.
- `dotnet-instrumentation-launch`: the outcome after launch says that the walkthrough link is shown once in the run output.

## Impact

- **Code**: new `pkg/installer/followup.go` (`FollowUp` type); `pkg/installer/ingest_watch.go` (footer renders a `FollowUp`, no `otelguide` import); `pkg/installer/internal/otelguide/catalog.go` and a new `followup.go` (Go, .NET, Python, Java and Node.js entries, `Language.FollowUp`, `RuntimeFollowUp`; `FooterLine` removed from `print.go`); `pkg/installer/otel/otel.go` (`InstrumentationPlan.Execute`, `InstallOtelCollector`, `InstallOtelCollectorWithProject`, follow-up for a project without a plan), `standalone_runtime.go` (`InstallOtelGo`, `InstallOtelDotnet`), `golang_plan.go`, `dotnet_plan.go`, `python.go` (`InstallOtelPython`), `python_packages.go`, `nodejs.go`, `java.go` (`InstallOtelJava`), `java_multimodule.go`, `demo.go`; `cmd/install.go` and `cmd/setup.go`.
- **Feature flags**: none.
- **Self-monitoring**: no new events and no change to existing events.
- **Dependencies**: none.
- **Docs**: `CHANGELOG.md`.
- **In-flight changes**: `add-analyze-projects-command` adds a runtime argument to `InstallOtelCollectorWithProject` and edits `cmd/install.go`. This change edits the return value of the same function and the same command handler.
- **Rollback**: revert the change. No persisted state or config is involved.
- **Follow-ups**: replace the Python, Java and Node.js walkthrough URLs with `dt-url.net` short links once they exist.
