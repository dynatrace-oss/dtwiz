# Design

## Context

See proposal.md for motivation and specs/ for the required behavior.

Current state that shapes the approach:

- All project detection lives in `pkg/installer/otel`, unexported: `detectAvailableRuntimes()` defines the runtimes, `detectAllProjects(runtimes, roots)` checks each runtime's binary and fans out the per-runtime detectors, and every detector ends in `scanProjectDirs(markers, excludes, roots)`.
- `detectAllProjects` both decides availability and prints the `Skipping <runtime> instrumentation` lines to stdout. Unavailable runtimes are not scanned at all.
- `scanProjectDirs` always appends `~/.dtwiz/examples/` to the roots it is given. Its only caller chain into a scan is `InstallOtelCollectorWithProject`, via `selectScanRoots()`.
- `inferRuntimeFromPath` checks top-level markers in the order Java, Node.js, Python, Go, .NET. Runtimes are identified internally by display strings (`"Python"`, `"Node.js"`, `dotNetRuntimeName`), which `createRuntimePlan` switches on.
- `cmd/analyze.go` is a leaf with a local `--json` flag; it does not override root's `PersistentPreRun`.
- `pkg/analyzer` does not import `pkg/installer/otel`; the cheap cwd-only `project_techs` detection stays there and is untouched.

## Goals / Non-Goals

**Goals:**

- One detection path: `analyze projects` and `install otel` call the same detectors and the same availability check, so their results cannot drift.
- Business logic decoupled from Cobra and from presentation: `cmd` only reads flags and wires things together; `pkg` returns a plain-Go result; rendering is a separate package.
- Fail fast: `--runtime` validation on `install otel` happens before credentials are resolved or anything is changed.

**Non-Goals:**

- Moving detection out of `pkg/installer/otel` into its own package (possible follow-up; too large for this change).
- Reusing the new text renderer for the numbered selection list of `install otel`.
- Process matching for Go projects during a scan (today Go PIDs are matched only on the `--project` path; the inventory reports what the scan reports).
- A `--running` filter, runtime aliases, or multiple `--dir` roots.
- Changing the per-runtime commands `install otel-python`, `install otel-node`, `install otel-java`, `install otel-go` and `install otel-dotnet`. With `install otel --project <path> --runtime <id>` covering the same ground, these subcommands are expected to be removed in a separate change, so this change does not specify or align them. The `project-flag` spec is therefore only modified where `--runtime` contradicts it (runtime inference on `install otel`); its known gaps for these subcommands (only `otel-python` is named, and the missing-path error messages of the others differ from the specified one) are left for the removal change. Before they can be removed, `install otel` needs an equivalent of their `--service-name` flag, or a decision that it is not needed.

## Decisions

### D1: Layering

```text
cmd/analyze_projects.go        Cobra: flags --dir, --runtime; pass raw strings to pkg;
                               choose renderer by --json; fire self-monitoring
        |
        v
pkg/installer/otel             domain (project_inventory.go, runtime_id.go)
  ParseRuntimeFilter(string) ([]RuntimeID, error)
  ParseRuntime(string) (RuntimeID, error)
  DetectProjects(ProjectQuery) (ProjectInventory, error)
        |
        v  ProjectInventory (no json tags, no colors, absolute paths)
pkg/installer/otel/analyzeprojects   presentation
  RenderText(io.Writer, ProjectInventory) error
  RenderJSON(io.Writer, ProjectInventory) error
```

The domain stays in `pkg/installer/otel` because every detector it needs is unexported there. Exporting a small, intention-revealing API is far smaller than relocating the detectors. *Alternative:* a new `pkg/projects` that owns detection; rejected for this change (large move, mixed with logic changes).

The presentation package is separate because rendering is a different concern from detection and is consumed by `cmd` only. It is a public subpackage of `otel`, next to the inventory it renders, and exports only `RenderText` and `RenderJSON`; the JSON types, status names and quoting stay unexported. It is named after the command whose output it renders (`analyzeprojects.RenderJSON` at the call site), rather than a generic name such as `projectreport`. *Alternatives:* put renderers in `pkg/display` (rejected: `display` holds generic, method-agnostic helpers); a top-level `pkg/analyzeprojects` (rejected: separates the renderer from the only code it renders); `otel/internal/analyzeprojects` behind a wrapper in `otel` (rejected: `cmd` cannot import an `internal` package, and a wrapper in `otel` would create an import cycle unless the inventory types moved to a third package); or in `pkg/installer/otel` itself (rejected: mixes presentation into the domain package).

### D2: Domain types

```go
type RuntimeID string // "python", "java", "nodejs", "go", "dotnet"

type ProjectQuery struct {
    Dir      string      // absolute or relative; "" means working directory
    Runtimes []RuntimeID // empty means all enabled runtimes
}

type ProjectInventory struct {
    Roots    []string        // absolute
    Filter   []RuntimeID     // as requested; empty when unfiltered (drives the "Runtimes:" text line)
    Runtimes []RuntimeStatus // only those in scope, in identifier-set order
    Projects []InventoryProject
}

type RuntimeStatus struct { ID RuntimeID; Available bool; Reason string }

type ProjectStatus int // Instrumentable, ManualSteps, RuntimeUnavailable

type InventoryProject struct {
    Runtime RuntimeID
    Path    string // absolute
    Markers []string
    PIDs    []int
    Module  string
    Status  ProjectStatus
}
```

`DetectProjects` sorts `Projects` by path, then runtime identifier, so both renderers inherit the same order. Statuses are enums in the domain; their string forms (`instrumentable`, `manual_steps`, `runtime_unavailable`) live in the JSON renderer.

The status names describe the outcome of the install command, not the maturity of a runtime's support. *Alternative:* `detection_only` (rejected: it describes a stage of a runtime's support, which stops being true as that support grows; the install outcome does not). Which status a runtime gets is a property in the runtime table (`endsInManualSteps`), so a runtime that gains or loses automatic instrumentation changes one entry. Today every runtime is `Instrumentable` when its toolchain is usable. `ManualSteps` stays defined for runtimes added later whose install ends in manual steps.

`runtimeInfo` gains an `id RuntimeID` field; the internal display strings stay as they are so `createRuntimePlan` and the install flow are untouched. A single table maps identifier to `runtimeInfo`, which is also the source of the documented set and of the "valid: ..." error text.

### D3: Availability becomes data

The binary check inside `detectAllProjects` is extracted into `checkRuntimeAvailability(runtimeInfo) runtimeAvailability{available bool; reason string; message string}`:

- `reason` is the short form used by the inventory (`python3 not found on PATH`).
- `message` is today's full "Skipping ..." line, which `detectAllProjects` keeps printing for `install otel`, so that output is unchanged.

`exec.LookPath` in that check goes through a package-level function variable (like `goLookPath`) so tests can stub availability. A runtime without a binary check (empty `binName`) is always available; its plan reports a missing toolchain through its own prerequisite check, so the inventory reports its projects as `Instrumentable`.

`DetectProjects` calls the detector for every runtime in scope regardless of availability, then sets `Status = RuntimeUnavailable` for projects of unavailable runtimes, `ManualSteps` for runtimes marked `endsInManualSteps` (none today), and `Instrumentable` otherwise. It never writes to stdout.

### D4: Bundled examples root moves to root selection

`scanProjectDirs` stops appending `~/.dtwiz/examples/`. `selectScanRoots()` appends it (when it exists) to whatever roots it returns, in every branch. `defaultScanRoots()`, used by the per-runtime commands (`otel-python`, `otel-node`, `otel-java`, `otel-go`, `otel-dotnet`) and process correlation, appends it too, so those flows keep seeing the demo app as before. Because deduplication of matched directories happens inside a single `scanProjectDirs` call across all its roots, the "no duplicate when cwd is under examples" behavior is preserved. `DetectProjects` passes only its own root, so it gets no examples. *Alternative:* a boolean parameter on `scanProjectDirs` and all five detectors; rejected as it threads a flag through every signature for one caller difference.

### D5: Validation errors

The domain returns typed errors so `cmd` stays free of message logic:

- `UnknownRuntimeError{Value string; Valid []RuntimeID}` → `unknown runtime "<v>" (valid: python, java, nodejs, go, dotnet)`
- directory missing → `directory not found: <path>`

`ParseRuntimeFilter` splits on `,`, rejects empty elements, deduplicates, and validates against the identifier set. `ParseRuntime` additionally rejects a comma (`--runtime takes a single value`).

Cobra prints returned errors to stderr and `cmd.Execute()` exits 1, which yields the spec's exit codes without extra handling.

For self-monitoring, `install otel` reports a rejected `--runtime` or `--project` value with a separate telemetry error, `runtimeFlagError(err)` in `cmd/install_otel.go`: `&installer.ConfigError{MissingFields: []string{"project"}}` for `--runtime` without `--project`, and `MissingFields: []string{"runtime"}` for every other `ResolveProjectRuntime` error. The failed event is then `config_error`, like an invalid menu selection in `setup`; the error returned to the user stays the original one. *Alternatives:* an entry for the `otel` error types in `selfmonitoring.ClassifyError` (rejected: it makes the generic `selfmonitoring` package depend on `pkg/installer/otel`); an `Unwrap` on `UnknownRuntimeError` that returns a `ConfigError` (rejected: it covers only one of the five errors, since the sentinel and `fmt.Errorf` errors stay `unknown_error`, and it states a cause that does not exist). `analyze projects` sends only the completed event without a classification, like `analyze`, so it needs no mapping.

### D6: `install otel --runtime`

- `cmd/install_otel.go` adds `--runtime` to `installOtelCmd` only (not to `otel-python`, `otel-node`, `otel-java`, `otel-go` or `otel-dotnet`, whose runtime is implied).
- Before `getDtEnvironment()`, `cmd` calls `otel.ResolveProjectRuntime(projectPath, runtimeFlag) (RuntimeID, error)`, which rejects `--runtime` without `--project`, parses the value, and checks `hasRuntimeMarkers(path, id)`.
- `hasRuntimeMarkers` reuses the per-runtime marker lists that `inferRuntimeFromPath` already checks; `inferRuntimeFromPath` is rewritten as "first runtime in inference order whose markers are present", so both share one marker definition.
- `InstallOtelCollectorWithProjectRuntime` takes the runtime; when non-empty it replaces `inferRuntimeFromPath(projectPath)`. The existing `InstallOtelCollectorWithProject` delegates to it with an empty runtime, so its callers (`setup` via `InstallOtelCollector`, `install demo`, tests) stay unchanged.

### D7: Command wiring

- `analyzeCmd` keeps its `RunE` and `Args: cobra.NoArgs`; `analyzeProjectsCmd` is added as a child with `Args: cobra.NoArgs`. Cobra resolves the subcommand before the parent's `Args` check.
- `--json` moves to `analyzeCmd.PersistentFlags()`; `analyzeJSON` stays a package-level variable shared by both handlers (same pattern as `--dry-run`).
- `analyze`'s `Long` text mentions `analyze projects` so it shows up from `dtwiz analyze --help`.
- The `--runtime` usage text lists the identifier set. The set is fixed, so the usage text is set once when the flag is registered; no help func is needed to refresh it.
- Self-monitoring: `fireCompletedEvent(cmd, err)`; the existing parent/child mapping yields `command=analyze, method=projects`.

### D8: Rendering details

- Text: header with `display.ColorMessage`, divider, `Scanned: <root>` (plus `Runtimes: a, b` when filtered), table via `text/tabwriter` without colors inside cells (ANSI codes break column widths), footer only when projects exist. Paths are shown with `~` for the home prefix.
- Notes column joins, in this order: availability reason, `manual steps after install`, `PID n` / `PIDs a, b`, `module m`.
- JSON: private DTOs with snake_case tags; `pids`, `module`, `reason` use `omitempty`; `projects` is always an array (never `null`).
- No ready-made command line in the JSON. Each project carries `path` and `runtime`, which `install otel --project <path> --runtime <runtime>` accepts unchanged; the caller builds the call. Directory names come from the scanned tree and may contain characters that a shell interprets (`$(...)`, backticks, `&`, `%VAR%`). Safe quoting depends on the shell (POSIX shells, PowerShell, `cmd.exe`), which dtwiz does not know, so a precomputed string would allow command injection for an agent that runs it. *Alternatives:* double-quoting the path (rejected: `$(...)` and backticks still expand inside double quotes); POSIX single quotes (rejected: not safe in `cmd.exe`); an argument array such as `install_args` (deferred: safe, but a new contract that `path` and `runtime` already cover).

### D9: AGENTS.md convention

The CLI conventions gain one line: a parent command may also be runnable (own `RunE`, `Args: cobra.NoArgs`) when the bare verb is meaningful on its own, as with `analyze`.

## Risks / Trade-offs

- [Detectors print to stdout somewhere other than `detectAllProjects`] → a JSON-output test captures stdout of `analyze projects --json` with an unavailable runtime and asserts it parses as a whole. The only other writer on the detection path, the large-scan progress notice in `scanProjectDirs`, now goes to stderr, for `install otel` too; it looks the same on a terminal.
- [Scanning unavailable runtimes costs time that `install otel` saves] → only in the inventory, and `--runtime` narrows it; `install otel` keeps skipping them.
- [Moving the examples root changes `scanProjectDirs` behavior that existing tests rely on] → update `home_scan_test.go` and related tests to assert the root via `selectScanRoots`; keep the dedup scenario covered.
- [Hidden-directory skip could hide `~/.dtwiz/examples` when passed as `--dir`] → the walk does not apply the skip to the root itself; covered by a test for `--dir ~/.dtwiz/examples`.
- [Callers build the install call themselves and could quote the path incorrectly for their shell] → the README tells callers to pass the path as one argument without a shell, or to quote it for their shell; the JSON carries the path as plain data.
- [The listed `path`/`runtime` and the accepted flag values could diverge] → both derive from the same identifier table; a test runs `ResolveProjectRuntime` with the `path` and `runtime` of every project rendered for a fixture tree, including a directory name with shell characters.

## Migration Plan

Additive. No config or state migration. Rollback is reverting the change; `install otel` without `--runtime` behaves as before throughout.
