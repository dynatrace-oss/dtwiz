package analyzer

import (
	"runtime"
	"strings"
	"testing"
)

func TestAnalyzeSystem_BasicFields(t *testing.T) {
	info, err := AnalyzeSystem()
	if err != nil {
		t.Fatalf("AnalyzeSystem() returned error: %v", err)
	}

	switch runtime.GOOS {
	case "linux":
		if info.Platform != PlatformLinux {
			t.Errorf("expected platform %q, got %q", PlatformLinux, info.Platform)
		}
	case "darwin":
		if info.Platform != PlatformDarwin {
			t.Errorf("expected platform %q, got %q", PlatformDarwin, info.Platform)
		}
	case "windows":
		if info.Platform != PlatformWindows {
			t.Errorf("expected platform %q, got %q", PlatformWindows, info.Platform)
		}
	}
	if info.Arch != runtime.GOARCH {
		t.Errorf("expected arch %q, got %q", runtime.GOARCH, info.Arch)
	}
	if s := info.Summary(); s == "" {
		t.Error("Summary() returned empty string")
	}
}

func TestSystemInfoSummary_WithDetectedCloudAndRuntimeSignals(t *testing.T) {
	t.Parallel()

	info := &SystemInfo{
		Hostname:         "host-1",
		Platform:         PlatformLinux,
		Arch:             "amd64",
		ContainerRuntime: ContainerRuntimeDocker,
		Orchestrator:     OrchestratorKubernetes,
		Docker: &DockerInfo{
			Available:             true,
			ServerVersion:         "27.0.0",
			Variant:               "Docker Desktop",
			RunningContainerCount: 3,
		},
		Kubernetes: &KubernetesInfo{
			Available:    true,
			Distribution: "EKS Bottlerocket",
			Context:      "prod",
			NodeCount:    4,
		},
		OtelCollector:   true,
		OtelBinaryPath:  "/opt/otelcol",
		OneAgentRunning: true,
		AWS: &AWSInfo{
			Available: true,
			AccountID: "111111111111",
			Region:    "eu-west-1",
			Services:  []AWSService{{Name: "Lambda", Count: 2}, {Name: "RDS", Count: 1}},
		},
		Azure: &AzureInfo{
			Available:      true,
			SubscriptionID: "sub-123",
			Services:       []AzureService{{Name: "VMs", Count: 5}},
		},
		GCP: &GCPInfo{
			Available: true,
			ProjectID: "project-123",
			Services:  []GCPService{{Name: "Cloud Run", Count: 6}},
		},
		Services: []string{"nginx", "redis"},
	}

	summary := info.Summary()
	for _, want := range []string{
		"Linux  amd64  (host-1)",
		"/opt/otelcol  (running)",
		"Docker Desktop  version 27.0.0, 3 containers running",
		"EKS Bottlerocket  context=prod  nodes=4",
		"account=111111111111  region=eu-west-1  services: Lambda (2), RDS (1)",
		"subscription=sub-123  services: VMs (5)",
		"project=project-123  services: Cloud Run (6)",
		"This host:",
		"OneAgent:",
		"running",
		"Runtimes:",
		"nginx, redis",
	} {
		if !strings.Contains(summary, want) {
			t.Fatalf("Summary() missing %q:\n%s", want, summary)
		}
	}
}

func TestSystemInfoSummary_WithMissingClouds(t *testing.T) {
	t.Parallel()

	info := &SystemInfo{
		Hostname: "host-2",
		Platform: PlatformDarwin,
		Arch:     "arm64",
		GCP:      &GCPInfo{Authenticated: true},
	}

	summary := info.Summary()
	for _, want := range []string{
		"macOS  arm64  (host-2)",
		"OpenTelemetry:",
		"<none>",
		"set a project with 'gcloud config set project PROJECT_ID'",
		"macOS not supported",
	} {
		if !strings.Contains(summary, want) {
			t.Fatalf("Summary() missing %q:\n%s", want, summary)
		}
	}
}

func TestSystemInfoCloudDetected(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		info      SystemInfo
		wantAzure bool
		wantGCP   bool
	}{
		{name: "nil clouds"},
		{name: "available clouds", info: SystemInfo{Azure: &AzureInfo{Available: true}, GCP: &GCPInfo{Available: true}}, wantAzure: true, wantGCP: true},
		{name: "configured but unavailable", info: SystemInfo{Azure: &AzureInfo{}, GCP: &GCPInfo{}}, wantAzure: false, wantGCP: false},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.info.AzureDetected(); got != tt.wantAzure {
				t.Fatalf("AzureDetected() = %v, want %v", got, tt.wantAzure)
			}
			if got := tt.info.GCPDetected(); got != tt.wantGCP {
				t.Fatalf("GCPDetected() = %v, want %v", got, tt.wantGCP)
			}
		})
	}
}
