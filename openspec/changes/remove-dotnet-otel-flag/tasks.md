# Tasks

Scope: remove the `DotNetOtel` feature flag and its gating. Nothing else about .NET changes. The `add-analyze-projects-command` change is updated separately (design D3). Test conventions: `docs/contributing/testing.md`.

## 1. Remove the flag from the registry

- [x] 1.1 Delete `DotNetOtel` from `pkg/featureflags/featureflags.go` and its tests; verify in `pkg/featureflags/featureflags_test.go` that `List()` no longer contains it and `ApplyCLIOverrides` rejects `--dotnet-otel` (spec - feature-flag-registry, REMOVED `DotNetOtel` flag; design D1).
- [x] 1.2 Update `cmd/status_test.go` so the Feature Flags section no longer expects `DTWIZ_DOTNET_OTEL`; verify in `cmd/status_test.go`.

## 2. Remove the gating from .NET behavior

- [x] 2.1 Remove the flag checks in `pkg/installer/otel/otel.go` (scan, `--project` inference, language list); verify in `pkg/installer/otel/otel_test.go` and `dotnet_project_test.go`: project listed without flag, `--project ./api` starts the .NET flow, `.NET` absent from the no-detection list (spec - dotnet-project-detection "Project listed", "Explicit .NET project path"; dotnet-instrumentation-plan "Project selected").
- [x] 2.2 Remove the flag checks in `pkg/installer/otel/uninstall.go` and `uninstall_dotnet.go`; verify in `uninstall_dotnet_test.go`: section shown when artifacts exist, hidden when none (spec - dotnet-otel-uninstall "Artifacts exist", "Nothing from .NET").
- [x] 2.3 Update `test/e2e/otel_dotnet_test.go` to run without the flag; verify with `make test` and the e2e target for .NET.

## 3. Docs and changelog

- [x] 3.1 Remove flag mentions in `README.md` and search for leftovers; verify `grep -rniE "dotnet-otel|DOTNET_OTEL|DotNetOtel" --exclude-dir=.git --exclude-dir=archive .` finds only `CHANGELOG.md` history and the artifacts of this change.
- [x] 3.2 Add `CHANGELOG.md` Unreleased entries: Changed (general availability) and Removed (the flag, with `--dotnet-otel` now an unknown-flag error); verify with `make markdownlint`.

## 4. Integration

- [x] 4.1 Run `make test`, `make lint` and `make markdownlint`; verify they pass.
- [x] 4.2 Run `openspec validate remove-dotnet-otel-flag --strict`; verify it passes.
- [x] 4.3 Manual run: `dtwiz install otel --dotnet-otel` fails with an unknown-flag error; `dtwiz install otel --dry-run` in a directory with a `.csproj` lists the .NET project. Record any gaps.

## Workflow follow-up

- Update `add-analyze-projects-command` with `/opsx:update` (design D3).
- Archive this change, then edit the two Purpose sentences that still mention the flag in `dotnet-project-detection` and `dotnet-otel-instrumentation` (design D2).
