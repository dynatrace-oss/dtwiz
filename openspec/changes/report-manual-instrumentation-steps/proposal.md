# Proposal

## Why

When dtwiz can instrument an application only in part, the user does not see clearly what dtwiz did and what is still missing:

- Go and .NET plans find out during the run that a service needs manual steps: a build fails, a service is not supported, or the Go client-only fallback traces outgoing HTTP calls only. The plans print the reason, the walkthrough link and the environment variables in the middle of the build and launch output (`printManualSteps` in `pkg/installer/otel/golang_plan.go` and `pkg/installer/otel/dotnet_plan.go`).
- The post-install watch starts right after that output and pushes it off the screen. The watch footer does not repeat the link, because a plan cannot report a manual outcome back to `cmd/`. The design of the archived change `handle-unsupported-otel-languages` names this gap as a follow-up.
- `dtwiz install otel-go` and `dtwiz install otel-dotnet` print a warning when no collector listens on the resolved port. This warning is lost in the same way, although no data reaches Dynatrace without a collector.
- In the bundled flow, a Node.js or Python project for which dtwiz finds no entrypoint gets only the collector. The reason is printed once, before the preview. After the install, nothing reminds the user that the application still sends no data.

The root cause is the same in all cases: every step prints its own result at the moment it happens, and nothing collects the results into one view at the end.

## What Changes

- After a confirmed install that instrumented an application, or tried to, dtwiz prints one summary block before the ingest watch starts. The block has two parts:
  - "What dtwiz did": the collector, and each service with its result: instrumented and launched, partly instrumented (for example Go client-only, with its guide link), or failed.
  - "What you still need to do": a numbered list of the steps without which no data reaches Dynatrace, each with its guide link, environment variables, file or log path as they apply. The part is left out when nothing is left to do.
- The block is a plain list with indented details. It does not depend on the terminal width. Without a TTY, it is the same text without colours. Links are printed as plain URLs.
- The block is also printed when the install fails after instrumentation was tried (exit code 1). It is not printed when the collector installation fails, after `--dry-run`, after a declined confirmation, after a skipped project selection, or after selecting a language from the unsupported-language list.
- Go and .NET print their manual steps (reason, guide link, environment variables) only in the block, no longer inline during the run. The Go line `Outgoing HTTP calls only (client-only instrumentation): ...` is replaced by the `partial` entries. Other progress lines (builds, launches, process summary) stay inline.
- The Go manual steps list the environment variables and the guide link. The spec requirement that they also list the packages to add is dropped: dtwiz does not print the packages today, and the guide covers them.
- `install otel-go` and `install otel-dotnet` report the collector in the block: found on its port, or a to-do to start it with `dtwiz install otel-collector`. The separate warning is replaced by this item. `install otel-python`, `otel-node` and `otel-java` get the same item.
- When steps are left to do, the post-install watch footer shows a reminder of at most two lines: the number of steps, and the first guide link with the number of further links. The QuickStart line stays.
- Node.js and Python projects without an entrypoint in the bundled flow, Python, Java and Node.js plans, and RUM manual tag placement (only with `--experimental` / `DTWIZ_EXPERIMENTAL=true`) report into the same block. RUM is the check that the block is not tied to a language.
- The work is done in two phases within this one change. This is a deliberate choice instead of one change per step: the design is shared, and the phases are reviewed and implemented separately. Phase 1: the block, the footer reminder, Go and .NET, and the collector item of `otel-go` and `otel-dotnet`. Phase 2: Node.js, Python, Java, RUM, and the collector item of the other standalone commands.
- Exit codes do not change. A run in which no instrumentation was tried and the collector runs exits with 0. A run in which instrumentation was tried exits with 1 only when every attempt failed. Go and .NET behave like this today.
- No breaking changes.
- Not in scope: the preview and `--dry-run` output (they stay as they are), self-monitoring events for partial results, standalone `otel-python` and `otel-node` runs that stop before the confirmation because no plan was found, RUM tag injection (dtwiz does not inject a tag today), a footer reminder for `dtwiz install demo`, and moving the Go and .NET guide links into the `otelguide` catalog.

## Capabilities

### New Capabilities

- `otel-install-summary`: the summary block after an OpenTelemetry install: when it is printed, its two parts, the kinds of entries, the collector entry, the output without a TTY, and the reminder in the post-install watch footer.

### Modified Capabilities

- `go-otel-instrumentation`: the client-only fallback is shown as a partly instrumented service in the summary; the manual steps are part of the summary instead of the run output and no longer promise a package list.
- `dotnet-instrumentation-plan`: the manual steps and the walkthrough link are part of the summary, as a numbered step with a plain guide URL.
- `dotnet-instrumentation-launch`: the manual steps are shown once in the run output, and the watch footer repeats the walkthrough link in its reminder.
- `otel-collector-install`: the standalone commands report the collector in the summary instead of printing a separate warning when nothing listens on the resolved port.

## Impact

- **Code**: new package `pkg/installer/otel/internal/report` (summary builder and printer); `pkg/installer/otel/otel.go` (`InstrumentationPlan.Execute`, `InstallOtelCollector`, `InstallOtelCollectorWithProject`), `pkg/installer/otel/standalone_runtime.go`, `golang_plan.go`, `dotnet_plan.go`, `python.go`, `nodejs.go`, `java.go`, `collector.go` (`warnIfCollectorUnreachable`); `pkg/installer/pending_steps.go` (new public value for the footer) and `pkg/installer/ingest_watch.go`; `cmd/install.go` and `cmd/setup.go` pass the value to the watch.
- **Feature flags**: none new. The RUM entry exists only with `Experimental` (`--experimental`, `DTWIZ_EXPERIMENTAL`).
- **Self-monitoring**: no new events and no change to existing events. A "partial" outcome is a follow-up.
- **Dependencies**: none.
- **Docs**: `CHANGELOG.md`; README only if it shows the run output of `install otel`.
- **In-flight changes**: `add-analyze-projects-command` adds `--runtime` to `install otel` and changes `cmd/install.go` and the `--project` path of `InstallOtelCollectorWithProject`. This change edits the same function and command. Its artifacts are not edited by this change.
- **Rollback**: revert the change. No persisted state or config is involved.
- **Follow-ups**: self-monitoring for partial results; Go and .NET guide links in the `otelguide` catalog.
