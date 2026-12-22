# Testing

## Table of Contents

- [Running Tests](#running-tests)
- [Writing Unit Tests](#writing-unit-tests)
- [Writing Integration Tests](#writing-integration-tests)
- [Mocking Conventions](#mocking-conventions)

## Running Tests

```bash
# Run unit tests (with coverage)
make test

# Run unit tests and enforce the coverage threshold
make test-coverage

# Run a specific package
go test ./pkg/recommender/...

# Run a specific test function
go test -run TestGenerateRecommendations_Kubernetes ./pkg/recommender/

# Run with race detection
go test -race ./pkg/...
```

Integration tests require a live Dynatrace environment and are opt-in:

```bash
# Copy the template and fill in your credentials
cp .e2e.env.example .e2e.env

# Run integration tests (parallel by default)
make test-integration

# Run integration tests sequentially
make test-integration SEQUENTIAL=true
```

## Writing Unit Tests

Unit tests live next to the code they test (`pkg/foo/foo_test.go`).

**Naming:** `TestFunctionName_Scenario` — e.g., `TestGenerateRecommendations_Kubernetes`.

**Package:** use the `_test` suffix (`package recommender_test`) so tests only access exported symbols.

**Arrange / Act / Assert:** every test body is split into three phases, each introduced by its own comment line:

1. `// Arrange`: build inputs, fakes, servers, temp dirs, and expected values.
2. `// Act`: call the code under test. Usually this is a single statement.
3. `// Assert`: check results, errors, captured output, and recorded calls.

Rules:

- The phases appear once each and in this order. Never go back to an earlier phase: no assert, act again, assert again. If a test needs that, it's checking two behaviours, so split it into two tests or subtests.
- Act may hold more than one call when the test's claim is about how the results relate, e.g. "`PrintWarning` and `PrintError` produce different output". Put all the calls together under `// Act`, then compare them under `// Assert`.
- Act holds only calls to the code under test. Setup calls go under Arrange, even when they call production code (for example writing a config file the function will read).
- Put a blank line before `// Act` and before `// Assert` so the phases stand out.
- Leave out `// Arrange` only when there is nothing to set up. `// Act` and `// Assert` are always present.
- Use `// Act & Assert` only when the call and the check can't be separated, e.g. a `defer`/`recover` panic check, or a helper that fails the test itself (`assertRunEValidatesPlatformToken`). Don't use it just to save a line.
- In table-driven tests the table holds the case data, and the phases go inside the `t.Run` body. Per-case setup goes under `// Arrange` there.
- `t.Cleanup`/`defer` for resources created during Arrange belong in Arrange.
- In integration tests, cleanup checks (for example an uninstall followed by verification) are a separate test step or subtest with their own phases, not a fourth phase.

```go
func TestAPIURL_ConvertsPlatformURLToClassic(t *testing.T) {
    // Arrange
    platformURL := "https://abc12345.apps.dynatrace.com/"
    want := "https://abc12345.live.dynatrace.com"

    // Act
    got := installer.APIURL(platformURL)

    // Assert
    assert.Equal(t, want, got)
}
```

**Structure:** prefer table-driven tests for multiple scenarios:

```go
func TestAuthHeader(t *testing.T) {
    tests := []struct {
        name  string
        token string
        want  string
    }{
        {
            name:  "API token gets Api-Token scheme",
            token: "dt0c01.abc",
            want:  "Api-Token dt0c01.abc",
        },
        {
            name:  "platform token gets Bearer scheme",
            token: "dt0s16.xyz",
            want:  "Bearer dt0s16.xyz",
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            // Act
            got := installer.AuthHeader(tt.token)

            // Assert
            assert.Equal(t, tt.want, got)
        })
    }
}
```

Existing tests predate this convention. Apply it to every test you write, and to any existing test whose body you change substantially. Don't reformat untouched tests as a side effect of an unrelated change.

**Assertions:** use [testify](https://github.com/stretchr/testify) for the checks in the Assert phase, not `if` blocks with `t.Errorf`/`t.Fatalf`.

- `require` stops the test when the check fails, like `t.Fatalf`. Use it when the next lines depend on the result: `require.NoError(t, err)` before you use the returned value, `require.Len(t, items, 1)` before you read `items[0]`.
- `assert` records the failure and continues, like `t.Errorf`. Use it for all other checks, so that one run reports every failed check.
- Put the expected value first: `assert.Equal(t, want, got)`. testify labels the two values "expected" and "actual" in its diff.
- Check one value per assertion. Don't join conditions with `||` into one `if` or one `assert.True`; write one assertion for each value, so the failure says which value is wrong.
- Use the most specific assertion for the check (see the table below). Use `assert.True`/`assert.False` only when no specific assertion fits.
- Add a message only when the failure output alone does not tell what was checked, for example inside a loop: `assert.Equal(t, otel.RuntimeJava, p.Runtime, "project %s", p.Path)`. Don't repeat values in the message that testify prints itself.
- Test helpers that can fail the test (setup that writes files, decoding of output) use `require` too, and call `t.Helper()`.

| Check                                                  | Use                                                                       |
| ------------------------------------------------------ | ------------------------------------------------------------------------- |
| Equal values, including slices, maps and structs       | `assert.Equal` (not `reflect.DeepEqual`)                                  |
| No error                                               | `require.NoError`, or `assert.NoError` when nothing later uses the result |
| Error matches a sentinel (`errors.Is`)                 | `assert.ErrorIs`                                                          |
| Error has a type (`errors.As`)                         | `require.ErrorAs`                                                         |
| Exact error text                                       | `assert.EqualError`                                                       |
| Error text contains a substring                        | `assert.ErrorContains`                                                    |
| String contains a substring, slice contains an element | `assert.Contains`                                                         |
| Length                                                 | `require.Len` before an index, else `assert.Len`                          |
| Empty or nil                                           | `assert.Empty`, `assert.Nil`, `assert.NotNil`                             |
| Same pointer                                           | `assert.Same`                                                             |

`assert.Empty` also passes for a nil slice. When the test must make sure that a slice is empty and not nil (for example because it is encoded as `[]` and not `null`), add `assert.NotNil`.

Existing tests predate this convention too. Use testify in every test you write. When your change touches an existing test, you can convert that test to testify as well; then convert all of its assertions, so that one test does not mix the two styles. Don't convert untouched tests as a side effect of an unrelated change.

Use `httptest.NewServer` when testing code that makes HTTP calls — no real network needed:

```go
srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
    fmt.Fprintln(w, `{"status":"ok"}`)
}))
defer srv.Close()
```

Use `t.TempDir()` for any files written during a test — Go cleans it up automatically after the test.

## Writing Integration Tests

Integration tests live in `test/e2e/` and carry the `//go:build integration` build tag. They run against a real Dynatrace environment and verify that installer commands actually work end-to-end.

**Required environment variables:**

| Variable                 | Description                    |
| ------------------------ | ------------------------------ |
| `TEST_DT_ENVIRONMENT`    | Your Dynatrace environment URL |
| `TEST_DT_ACCESS_TOKEN`   | Classic API token (`dt0c01.*`) |
| `TEST_DT_PLATFORM_TOKEN` | Platform token (`dt0s16.*`)    |

Set these in `.e2e.env` (gitignored). `make test-integration` loads the file automatically.

**Test setup:** call `integration.Parallelize(t)` then `integration.SetupIntegration(t)` at the start of each test. `Parallelize` marks the test as parallel (respects `SEQUENTIAL=true`); `SetupIntegration` validates environment variables, creates a shared `client.Client`, and returns a `TestEnv` with a unique `TestID` and a `t.TempDir()` for scratch files.

```go
//go:build integration

package e2e_test

import "github.com/dynatrace-oss/dtwiz/test/integration"

func TestMyInstaller(t *testing.T) {
    integration.Parallelize(t)
    env := integration.SetupIntegration(t)

    svcName := env.TestID + "-my-svc"
    // call installer functions, pass env.EnvURL / env.AccessToken / env.PlatformToken
    // use env.Client to query Dynatrace and assert the expected state
}
```

**Fixtures:** sample applications for language-specific OTel tests live in `test/fixtures/`. Each fixture is a minimal runnable app. Use them as the target directory when testing `install otel-*` commands.

**Assertions:** use `test/integration/grail` helpers to query Dynatrace via DQL and verify that telemetry actually arrived. Poll with a timeout rather than sleeping — the `grail.WaitFor*` helpers handle this.

**Tests with extra infrastructure prerequisites:** some lifecycle tests need more than a Dynatrace tenant and skip (or fail with an actionable message) when their prerequisite isn't met:

| Test                                                           | Extra prerequisite                                                                                                                                                                    | Behavior when missing                                                                 |
| -------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------- |
| `TestKubernetesLifecycle`                                      | `kubectl` + `helm` on PATH, and a cluster reachable via the current kubeconfig context (point it at a disposable cluster, e.g. kind/minikube — the test does not provision one)       | Skips                                                                                 |
| `TestAzureLifecycle`                                           | `az` CLI logged in (`az login`) to a subscription where the signed-in account can create App Registrations and role assignments at subscription scope                                 | Skips if `az` isn't installed; fails with instructions if installed but not logged in |
| `TestOTelDotnetAutoInstrumentation`, `TestOTelDotnetUninstall` | `dotnet` 10 SDK or newer on PATH and network access (downloads the OpenTelemetry .NET instrumentation). They run with an isolated `HOME`, so the real `~/.opentelemetry` is untouched | Skips if no .NET 10 SDK is found                                                      |

These tests create and tear down real cluster/cloud resources, so point them at disposable environments.

## Mocking Conventions

The following test helpers are defined in `pkg/installer/testhelpers_test.go` and `pkg/installer/otel_test.go`. Use them instead of reimplementing the same patterns.

| Helper                                 | Use when                                                                       |
| -------------------------------------- | ------------------------------------------------------------------------------ |
| `setTestWorkingDir(t, dir)`            | Code under test uses `os.Getwd()` as a scan root (project detection functions) |
| `setTestStdin(t, input)`               | Code under test prompts the user for input                                     |
| `captureStdout(t, fn)`                 | Asserting on printed output                                                    |
| `managedProcessHelperCommand(t, mode)` | Testing code that spawns and manages subprocesses                              |

Both `setTestWorkingDir` and `captureStdout` hold a package-level mutex (`cwdMu` / `stdoutMu`) for the duration of the test because `os.Chdir` and `os.Stdout` are process-global. Tests using these helpers must not run in parallel.

For **binary availability** (e.g. `java`, `node` on PATH), use `t.Setenv("PATH", "")` to simulate the binary being absent, or point PATH at a temp directory containing a stub script.

For **HTTP calls**, use `httptest.NewServer` — pass `srv.URL` to the function under test instead of a real Dynatrace URL. See `pkg/installer/oneagent_test.go` for examples covering success, auth failure, and unexpected status codes.
