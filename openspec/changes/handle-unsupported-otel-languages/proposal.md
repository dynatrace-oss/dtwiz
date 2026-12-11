# Proposal

## Why

For C++, Elixir, Erlang, PHP, Ruby and Rust, dtwiz has no instrumentation support, but it does not tell the user this clearly or early enough:

- The interactive project prompt (`dtwiz setup`, `dtwiz install otel`) lists these languages under "Following languages don't support automatic project detection yet". This is wrong: the gap is instrumentation, not detection, and "yet" makes a promise.
- After the user selects one of these languages, the walkthrough link appears only in the footer of the post-install watch screen. With `--dry-run`, a cancelled confirmation, or a missing platform token, the watch does not run and the user never sees the link.
- `dtwiz install otel --project <dir>` on a Rust, Ruby or PHP project stops with `could not detect runtime from project path` and exit code 1. `inferRuntimeFromPath` knows only the runtimes that dtwiz instruments, so the user gets neither an explanation nor a link, and no collector.
- The language names and links exist twice: `manualLanguages` in `pkg/installer/otel/otel.go` and `otelLangNames` in `pkg/installer/ingest_watch.go`.

## What Changes

- One catalog holds every language that dtwiz cannot instrument: display name, fixed letter key, `dt-url.net/otel-<slug>` short link, and the project marker files used to recognise it. The prompt, the `--project` path and the watch footer all read from it.
  - Links stay `dt-url.net` short links, not the `docs.dynatrace.com` pages they redirect to, because the short links stay stable when the docs move.
  - C++ has no marker. A `.cpp` file or `CMakeLists.txt` is not sufficient evidence, because the directory can be a native library of a project in another language.
  - `[o] Other language` stays and keeps its current target, `https://dt-url.net/otel-walkthroughs`, which redirects to `opentelemetry.io`. This is intentional.
- Interactive prompt (`dtwiz setup`, `dtwiz install otel` without `--project`):
  - The numbered list keeps only projects that dtwiz instruments automatically. The recursive scan does not change.
  - The letter list stays static: C++, Elixir, Erlang, PHP, Ruby, Rust, then `[o] Other language` and `[s] Skip`. Its heading states that dtwiz cannot instrument these languages automatically.
  - Selecting a letter prints the message and the link immediately, before the install preview. The watch footer still repeats the link after the install.
- `dtwiz install otel --project <dir>`:
  - Markers of supported runtimes are checked first; when a directory has both, the supported runtime wins, as today.
  - A marker of an unsupported language prints that dtwiz cannot instrument it automatically, plus its link, and then shows the normal collector preview and confirmation. On confirmation (or with `--yes`), the collector is installed without instrumentation and the watch footer repeats the link. Exit code 0. With `--dry-run`, the message and link are still printed.
  - No known marker: the command stops with `no project found in <dir>` and exit code 1, before any preview. This replaces `could not detect runtime from project path`.
  - A missing path keeps its current error, `project path not found: <path>`.
- **BREAKING** (exit code): `dtwiz install otel --project <dir>` on a directory with a Ruby, Rust, PHP, Elixir or Erlang marker used to exit 1 without installing anything. It now offers the collector and exits 0 when the user accepts.
- Not in scope: detecting unsupported-language projects in the recursive scan, marking letter entries as "found", and any auto-instrumentation for the listed languages.

## Capabilities

### New Capabilities

- `otel-manual-instrumentation-guidance`: which languages dtwiz cannot instrument, their names, letter keys, short links and markers; how the interactive prompt presents them; the message and link shown on selection and in the watch footer.

### Modified Capabilities

- `project-flag`: `install otel --project <dir>` recognises unsupported languages from their markers and offers the collector with a walkthrough link; a directory with no known marker fails with `no project found in <dir>`.

## Impact

- **Code**: new catalog package under `pkg/installer/internal/` (location so that both `pkg/installer/otel` and `pkg/installer/ingest_watch.go` can import it); `pkg/installer/otel/otel.go` (`manualLanguages`, `activeManualLanguages`, `printProjectList`, `selectProject`, `inferRuntimeFromPath`, `InstallOtelCollectorWithProject`); `pkg/installer/ingest_watch.go` (`otelLangNames` and the footer link). `cmd/install.go` and `cmd/setup.go` keep passing the selected language to the watch.
- **Feature flags**: none.
- **Self-monitoring**: no new events. `--project` on an unsupported language now reports a completed install instead of a failed one.
- **Dependencies**: none.
- **Docs**: README, if it describes the `--project` behavior or the language list.
- **In-flight changes**: `add-analyze-projects-command` adds `--runtime` to `install otel` and changes the same `--project` path in `InstallOtelCollectorWithProject` and `inferRuntimeFromPath`. Whoever implements that change must know about this one; this change does not edit its artifacts.
- **Rollback**: revert the change. No persisted state or config is involved.
