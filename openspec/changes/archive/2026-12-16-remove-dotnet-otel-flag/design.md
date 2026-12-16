# Design

## Context

See proposal.md for motivation. The flag is the `DotNetOtel` entry in `pkg/featureflags/featureflags.go`; it is read in `pkg/installer/otel/otel.go` (project scan, `--project` inference, the "no automatic detection" language list), `pkg/installer/otel/uninstall.go` and `uninstall_dotnet.go` (cleanup gating). It is shown by `dtwiz status` and `--help` through the generic registry listing, and `cmd/status_test.go` and `test/e2e/otel_dotnet_test.go` reference it.

## Goals / Non-Goals

**Goals:**

- .NET behaves like the other runtimes with no flag, and nothing else about it changes.

**Non-Goals:**

- Changing `AllRuntimes` or `Experimental`: they are unrelated to .NET.
- Keeping a deprecated no-op `--dotnet-otel` flag: rejected below.

## Decisions

### D1. The flag is deleted, not deprecated

`DotNetOtel` is removed from the registry together with its CLI flag and env var. `--dotnet-otel` becomes an unknown-flag error and `DTWIZ_DOTNET_OTEL` is ignored.

*Alternative:* keep a hidden no-op flag for a release (rejected because the flag was opt-in and experimental, so a clean removal costs little, and a no-op flag would need its own spec and removal later).

### D2. Main specs change only through this change's delta specs

The five affected main specs are updated by archiving this change. The requirements that were conditional on the flag, and lose their flag-off scenarios, are REMOVED and re-ADDED under flag-free names (a MODIFIED block must keep every existing scenario); the two requirements that only drop the flag from their wording are MODIFIED; the `DotNetOtel` registry requirement is REMOVED. The `## Purpose` sections of `dotnet-project-detection` and `dotnet-otel-instrumentation` still mention the flag; deltas cannot change a Purpose, so those two sentences are edited in the main specs after archive.

*Alternative:* edit the main specs directly (rejected: the project's rule is that specs change through the change workflow).

### D3. Coordination with `add-analyze-projects-command`

That in-flight change gates `dotnet` in `project-inventory` on `DotNetOtel` (its proposal, design D-sections, tasks 5.1 and its delta spec). It must be revised through `/opsx:update add-analyze-projects-command` so `dotnet` is always a valid runtime identifier. Both changes touch `pkg/installer/otel/otel.go`; whichever lands second resolves the conflict. Once both land, `dotnet` is always listed by `analyze projects`.

## Risks / Trade-offs

- [Scripts passing `--dotnet-otel` break] → Called out as **BREAKING** in the proposal and in a Removed entry in `CHANGELOG.md`. Accepted: experimental, opt-in flag.
- [Behavior shifts for users who never opted in: .NET projects now appear in project lists and are launched after confirmation] → The existing preview and confirmation flow applies, and e2e tests in `test/e2e/otel_dotnet_test.go` cover it.
- [Stale references to the flag] → Task 3.1 greps the repository for `dotnet-otel`, `DOTNET_OTEL` and `DotNetOtel`.
