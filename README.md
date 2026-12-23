# dtwiz

**Dynatrace Ingest CLI** — analyzes your system and deploys the best Dynatrace observability method.

`dtwiz` is a Go CLI that analyzes your system and deploys the best Dynatrace observability method automatically.

![dtwiz - automatic data onboarding](docs/assets/dtwiz-animated.gif)

> **Early Development**: This project is in active development. If you encounter any bugs or issues, please [file a GitHub issue](https://github.com/dynatrace-oss/dtwiz/issues/new). Contributions and feedback are welcome!
>
> **Note:** `dtwiz` sends a telemetry event to your Dynatrace environment on every command invocation. These events count against your environment's event ingest quota. See [Self-monitoring](#self-monitoring) for details and how to query them.

## Table of Contents

- [Quickstart](#quickstart)
  - [Linux / macOS](#linux--macos)
  - [Windows (PowerShell)](#windows-powershell)
- [Prerequisites](#prerequisites)
  - [Platform token scopes](#platform-token-scopes)
  - [Log in with your browser (experimental)](#log-in-with-your-browser-experimental)
- [Installation](#installation)
  - [Install channels](#install-channels)
- [Supported versions](#supported-versions)
  - [OneAgent](#oneagent)
  - [OpenTelemetry Collector](#opentelemetry-collector)
- [Available commands](#available-commands)
- [Flags](#flags)
  - [`--yes` / `-y`](#--yes---y)
  - [`--project <path>`](#--project-path)
  - [`--runtime <id>`](#--runtime-id)
- [Self-monitoring](#self-monitoring)
- [Demo](#demo)
- [Example workflow](#example-workflow)
- [JSON output](#json-output)
- [Building](#building)
- [Architecture](#architecture)

## Quickstart

Run the following commands in your terminal/console to install and launch `dtwiz`:

### Linux / macOS

```bash
export DT_ENVIRONMENT="https://<your-tenant-domain>"
export DT_PLATFORM_TOKEN="dt0s16.XXXX..."
source <(curl -sSL https://raw.githubusercontent.com/dynatrace-oss/dtwiz/main/scripts/install.sh)
dtwiz setup
```

> Requires bash or zsh. Using `source <(...)` makes `dtwiz` available in your current terminal immediately — no need to open a new one.

### Windows (PowerShell)

```powershell
$env:DT_ENVIRONMENT="https://<your-tenant-domain>"
$env:DT_PLATFORM_TOKEN="dt0s16.XXXX..."
irm https://raw.githubusercontent.com/dynatrace-oss/dtwiz/main/scripts/install.ps1 | iex
dtwiz setup
```

> Windows releases of `dtwiz` are code-signed by Dynatrace LLC. If Windows shows a **Windows protected your PC** dialog, see [Windows SmartScreen guidance](docs/troubleshooting/windows-smartscreen-guidance.md) for how to verify the signature before you run the file.

### Onboard with an AI agent

Prefer to let Claude or Cursor do it? Paste the prompt from
[skills/dtwiz/ONBOARDING.md](skills/dtwiz/ONBOARDING.md). The agent guides you step by step, sets up
only what you choose (this machine and its apps, Kubernetes, AWS, Azure, GCP), and your platform
token never goes into the chat.

## Prerequisites

Set the following environment variables before running `dtwiz`:

| Variable            | Description                                                                                                |
| ------------------- | ---------------------------------------------------------------------------------------------------------- |
| `DT_ENVIRONMENT`    | Your Dynatrace environment URL (e.g. `https://<your-tenant-domain>`)                                       |
| `DT_PLATFORM_TOKEN` | Platform token (`dt0s16.*`) — primary credential; used for Platform/DQL and (by default) Classic API calls |

For legacy environments where the platform token lacks Classic API access, opt into a Classic API token (`dt0c01.*`) by passing `--access-token` explicitly. It is intentionally **not** read from `DT_ACCESS_TOKEN` — so a leftover env var can never silently change which token authenticates Classic API calls.

### Platform token scopes

> **Recommended:** Generate your platform token via the [Dynatrace QuickStart](https://docs.dynatrace.com/docs/discover-dynatrace/get-started/quickstart-guide) app on your own tenant. This is the tested path and provisions the scopes `dtwiz` needs.

If you create the token manually, grant the following scopes. This list is a practical baseline covering the ingestion methods `dtwiz` supports; depending on which methods you install, you may not need all of them, and future features may require additional scopes.

| Group | Scopes |
| ------- | -------- |
| **Data acquisition** | `data-acquisition:events:ingest`, `data-acquisition:logs:ingest`, `data-acquisition:metrics:ingest` |
| **Extensions** | `extensions:configurations:read`, `extensions:configurations:write`, `extensions:definitions:read`, `extensions:definitions:write` |
| **Fleet management** | `fleet-management:activegate.connection-info:read`, `fleet-management:activegate.tokens:create`, `fleet-management:activegates:download`, `fleet-management:activegates:read`, `fleet-management:activegates:write`, `fleet-management:cluster-id:read`, `fleet-management:container-images:read`, `fleet-management:oneagent.connection-info:read`, `fleet-management:oneagent.tokens:read`, `fleet-management:oneagents:download`, `fleet-management:public-addresses:read` |
| **OpenPipeline** | `openpipeline:bizevents:ingest`, `openpipeline:events:ingest`, `openpipeline:events.custom:ingest`, `openpipeline:events.davis:ingest`, `openpipeline:events.sdlc:ingest`, `openpipeline:events.sdlc.custom:ingest`, `openpipeline:events.smartscape:ingest`, `openpipeline:logs:ingest`, `openpipeline:metrics:ingest`, `openpipeline:security.events:ingest`, `openpipeline:security.events.custom:ingest`, `openpipeline:traces:ingest` |
| **Real User Monitoring (RUM)** | `rum:frontends:write`, `rum:manual-insertion-tags:read` |
| **Settings** | `settings:objects:read`, `settings:objects:write` |
| **Storage (Grail)** | `storage:buckets:read`, `storage:entities:read`, `storage:events:read`, `storage:events:write`, `storage:files:write`, `storage:logs:read`, `storage:logs:write`, `storage:metrics:read`, `storage:metrics:write`, `storage:smartscape:read`, `storage:spans:read`, `storage:system:read` |

Tenant admins can also consult the **DtWiz Ingestion User** policy, which is provisioned by default on customer tenants. It captures the scopes and Grail schemas the `dtwiz` user needs and serves as a reference for what to grant.

### Log in with your browser (experimental)

Instead of creating a platform token, you can log in through the browser. This is behind the `oauth-login` feature flag (`--oauth-login` or `DTWIZ_OAUTH_LOGIN=true`).

```bash
export DTWIZ_OAUTH_LOGIN=true
dtwiz auth login --environment https://<your-tenant>.apps.dynatrace.com
dtwiz status
```

After login, `dtwiz` creates its own platform token, as the QuickStart app does: a service user named `dtwiz-service-user (<your email>)` with the **DtWiz Ingestion User** policy, and a token with the scopes above. Later commands use that token when you don't pass one.

- **Permissions.** Your user needs `iam:service-users:create`, `iam:service-users:use` and `iam:bindings:write` from an account policy. Without them, `dtwiz` names the missing permissions; use a QuickStart token instead.
- **Credential order.** `--platform-token`, then `DT_PLATFORM_TOKEN`, then the token from `dtwiz auth login`. Without `--environment` or `DT_ENVIRONMENT`, `dtwiz` uses dtctl's current context when it is logged in to that environment. It never writes dtctl's config.
- **Storage.** The session and the token are kept in `dtwiz`'s config directory, with the secrets in the OS keyring. Where there is no keyring (containers, CI runners), set `DTWIZ_TOKEN_STORAGE=file` to keep them in files only you can read.
- **`dtwiz auth status`** lists the environments you are logged in to. `dtwiz status` shows which credential is in use. Neither prints a token.
- **`dtwiz auth logout`** removes the session and the token from this machine. Configs `dtwiz` already wrote keep working; to revoke their token, delete the service user's platform tokens in **Identity & access management**, then the service user. Logging in again reuses the same service user.

## Installation

**Linux / macOS:**

```bash
source <(curl -sSL https://raw.githubusercontent.com/dynatrace-oss/dtwiz/main/scripts/install.sh)
```

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/dynatrace-oss/dtwiz/main/scripts/install.ps1 | iex
```

**Unattended install (CI, AI agents):** pass `--yes` / `-Yes` to skip the `Continue? [Y/n]` prompt. The install preview is still printed. `irm | iex` cannot pass parameters, so Windows uses a script block.

```bash
source <(curl -sSL https://raw.githubusercontent.com/dynatrace-oss/dtwiz/main/scripts/install.sh) --yes
```

```powershell
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/dynatrace-oss/dtwiz/main/scripts/install.ps1))) -Yes
```

**From source:**

```bash
git clone https://github.com/dynatrace-oss/dtwiz.git
cd dtwiz
make install
```

### Install channels

| Channel                           | Linux / macOS                                                    | Windows (PowerShell)                                             |
| --------------------------------- | ---------------------------------------------------------------- | ---------------------------------------------------------------- |
| Latest stable release _(default)_ | `source <(curl -sSL .../install.sh)`                             | `irm .../install.ps1 \| iex`                                     |
| Latest `main` branch snapshot     | `DTWIZ_CHANNEL=main source <(curl -sSL .../install.sh)`          | `$env:DTWIZ_CHANNEL="main"; irm .../install.ps1 \| iex`          |
| Specific PR/branch snapshot       | `DTWIZ_TAG=snapshot-<branch> source <(curl -sSL .../install.sh)` | `$env:DTWIZ_TAG="snapshot-<branch>"; irm .../install.ps1 \| iex` |

The `main` channel is rebuilt automatically on every push to `main` and is intended for testing unreleased changes. It is not recommended for production use.

## Supported versions

### OneAgent

`dtwiz install oneagent` follows the system requirements defined by Dynatrace OneAgent. See [OneAgent requirements](https://docs.dynatrace.com/docs/ingest-from/dynatrace-oneagent/oa-requirements) for supported operating systems, architectures, and package manager prerequisites.

### OpenTelemetry Collector

`dtwiz install otel` and `dtwiz install otel-collector` deploy the [Dynatrace Distribution of the OpenTelemetry Collector](https://docs.dynatrace.com/docs/ingest-from/opentelemetry/collector). Refer to that page for supported collector versions and configuration options.

## Available commands

| Command | Description |
| --------- | ------------- |
| `dtwiz setup` | Interactive analyze → recommend → install workflow |
| `dtwiz analyze` | Detect platform, containers, K8s, existing agents, cloud, and services |
| `dtwiz analyze projects` | List application projects that can be instrumented with OpenTelemetry (no credentials needed, never prompts) |
| `dtwiz recommend` | Generate ranked ingestion recommendations |
| `dtwiz install oneagent` | Install Dynatrace OneAgent on this host |
| `dtwiz install kubernetes` | Deploy Dynatrace Operator on Kubernetes |
| `dtwiz install docker` | Install Dynatrace OneAgent for Docker _(experimental; enable with --experimental or DTWIZ_EXPERIMENTAL=true)_ |
| `dtwiz install otel` | Install/configure OTel Collector and instrument your application (Python, Java, Node.js, Go, and .NET) |
| `dtwiz install otel-collector` | Install the Dynatrace OpenTelemetry Collector only |
| `dtwiz install otel-dotnet` | Instrument a .NET project with OpenTelemetry against the existing collector |
| `dtwiz install otel-go` | Instrument a Go project with OpenTelemetry against the existing collector |
| `dtwiz install otel-java` | Instrument a Java project with OpenTelemetry |
| `dtwiz install otel-node` | Instrument a Node.js project with OpenTelemetry |
| `dtwiz install otel-python` | Instrument a Python project with OpenTelemetry |
| `dtwiz install demo` | Download the "schnitzel" demo app and instrument it end-to-end |
| `dtwiz install aws` | Set up Dynatrace AWS CloudFormation integration |
| `dtwiz install aws-lambda` | Install Dynatrace Lambda Layer on all functions |
| `dtwiz install azure` | Set up Dynatrace Azure Monitor integration |
| `dtwiz install gcp` | Set up Dynatrace Google Cloud Platform integration |
| `dtwiz uninstall oneagent` | Uninstall Dynatrace OneAgent from this host |
| `dtwiz uninstall kubernetes` | Remove Dynatrace Operator and DynaKube resources from Kubernetes |
| `dtwiz uninstall otel` | Kill running OTel Collector processes and remove installation files |
| `dtwiz uninstall aws` | Remove the Dynatrace AWS CloudFormation stack and monitoring configuration |
| `dtwiz uninstall aws-lambda` | Remove Dynatrace Lambda Layer from all functions |
| `dtwiz uninstall azure` | Remove the Dynatrace Azure Monitor integration |
| `dtwiz uninstall gcp` | Remove the Dynatrace Google Cloud integration; `--dynatrace-only` removes only the Dynatrace side, without `gcloud`, when the project was deleted or is no longer accessible |
| `dtwiz uninstall self` | Remove the dtwiz binary and its PATH entry |
| `dtwiz update otel` | Patch an existing OTel Collector config with the Dynatrace exporter |
| `dtwiz update azure` | Reconcile the Dynatrace Azure Monitor integration's monitoring configuration |
| `dtwiz update gcp` | Reconcile the Dynatrace Google Cloud integration's monitoring configuration |
| `dtwiz watch` | Live-watch for newly ingested data in Dynatrace (services, logs, traces, etc.); `--exit-on-data` stops after the first data arrives, or at the 10-minute timeout without prompting |
| `dtwiz status` | Show Dynatrace connection status and system state |

## Flags

### `--yes` / `-y`

Skip all confirmation prompts and apply changes automatically. Available on all `install`, `update`, and `uninstall` subcommands.

```bash
dtwiz install otel --yes
dtwiz uninstall oneagent -y
```

### `--project <path>`

Point `install otel`, `install otel-python`, `install otel-java`, `install otel-node`, `install otel-go`, or `install otel-dotnet` at a specific project directory instead of scanning interactively.

```bash
dtwiz install otel --project ./my-service
dtwiz install otel-python --project ./my-python-app
```

dtwiz cannot instrument PHP, Ruby, Rust, Elixir or Erlang applications automatically. When `install otel --project` points at such a project (found by `composer.json`, `Gemfile`, `Cargo.toml`, `mix.exs` or `rebar.config`), dtwiz prints the link to the language's instrumentation guide and installs the OTel Collector without instrumentation. A directory with no known project fails with `no project found in <path>`. This includes C++ projects: they have no reliable marker file, so `--project` cannot detect them. For C++, run `install otel` without `--project` and select `[c] C++` in the prompt to get its guide.

### `--runtime <id>`

On `install otel`, selects the runtime of the `--project` directory instead of inferring it, for example when one directory holds both a Node.js and a Python project. Accepted values, matched exactly: `python`, `java`, `nodejs`, `go`, `dotnet`. Requires `--project`.

```bash
dtwiz install otel --project ./api --runtime python
```

On `analyze projects`, `--runtime` takes a comma-separated list of the same values and limits the listing to those runtimes:

```bash
dtwiz analyze projects --runtime java,go
dtwiz analyze projects --dir ~/work/shop
```

Every project listed by `analyze projects --json` carries its `path` and `runtime`. `dtwiz install otel --project <path> --runtime <runtime>` accepts both values unchanged and installs exactly that project. Pass the path as one argument, without a shell, or quote it for your shell: directory names can contain characters that a shell interprets.

### `--host-property <KEY[=VALUE]>`

Assign custom host properties when installing OneAgent, for example to carry team, environment, or cost-center tags. Repeatable. Each value is passed to the OneAgent installer as `--set-host-property` and may contain only letters, digits, `.`, `_`, and `-`. _(Experimental; enable with `--oneagent-host-properties` or `DTWIZ_ONEAGENT_HOST_PROPERTIES=true`.)_

```bash
DTWIZ_ONEAGENT_HOST_PROPERTIES=true dtwiz install oneagent --host-property team=payments --host-property env=prod
```

## Self-monitoring

`dtwiz` sends `CUSTOM_INFO` events to your Dynatrace environment that record which commands ran, how far each run got, which monitoring was set up, and how long it took until data arrived. The install scripts send events too when `DT_ENVIRONMENT` is set. The events contain anonymous usage data only and count against your environment's event ingest quota.

See [Self-monitoring events](docs/self-monitoring/README.md) for every event, its properties, and sample queries.

## Demo

`dtwiz install demo` sets up a complete end-to-end observability demo in one command:

1. Downloads and extracts the [schnitzel](https://github.com/dietermayrhofer/schnitzel) demo app — a 4-service Python application — into `./schnitzel/` in your current directory.
2. Installs Python if not present (via `brew` on macOS, `apt` on Debian/Ubuntu, `dnf` on RHEL/Fedora, `winget` on Windows).
3. Instruments the app with OpenTelemetry and starts sending traces, metrics, and logs to your Dynatrace environment.

```bash
dtwiz install demo          # interactive confirmation before applying
dtwiz install demo --yes    # skip confirmation
```

## Example workflow

```bash
# 1. Set credentials
export DT_ENVIRONMENT="https://<your-tenant-domain>"
export DT_PLATFORM_TOKEN="dt0s16.XXXX..."

# 2. Analyze the current system
dtwiz analyze

# 3. Get ranked recommendations
dtwiz recommend

# 4. Install the recommended method (e.g., Kubernetes)
dtwiz install kubernetes

# 5. Check status
dtwiz status
```

## JSON output

`analyze`, `analyze projects` and `recommend` support `--json` for structured output:

```bash
dtwiz analyze --json | jq .platform
dtwiz analyze projects --json | jq -r '.projects[] | select(.runtime == "nodejs") | .path'
dtwiz recommend --json | jq '.[0].method'
```

## Building

```bash
cd dtwiz
make build        # builds ./dtwiz binary
make test         # runs go test ./...
make install      # installs to $GOPATH/bin
make clean        # removes build artifacts
```

## Architecture

```text
dtwiz/
├── main.go
├── cmd/
│   ├── root.go       # Cobra root + persistent flags
│   ├── auth.go       # credential resolution (getDtEnvironment, accessToken, platformToken)
│   ├── analyze.go
│   ├── recommend.go
│   ├── setup.go
│   ├── install.go
│   └── status.go
└── pkg/
    ├── analyzer/     # System detection (platform, Docker, K8s, agents, cloud, services)
    ├── recommender/  # Recommendation engine
    └── installer/    # Shared utilities + per-method stubs
```

Credentials are read from the `DT_ENVIRONMENT` and `DT_PLATFORM_TOKEN` environment variables (or the `--environment` / `--platform-token` flags); a legacy Classic API access token is supplied only via the explicit `--access-token` flag. `dtwiz` doesn't store tokens itself, unless you use the experimental [browser login](#log-in-with-your-browser-experimental), which adds dtwiz's own token as the last source.
