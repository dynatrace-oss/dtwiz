package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/analyzer"
	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	awspkg "github.com/dynatrace-oss/dtwiz/pkg/installer/aws"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/azure"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/gcp"
	k8s "github.com/dynatrace-oss/dtwiz/pkg/installer/kubernetes"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/oneagent"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel"
	"github.com/dynatrace-oss/dtwiz/pkg/logger"
	"github.com/dynatrace-oss/dtwiz/pkg/selfmonitoring"
)

var installDryRun bool
var installAutoConfirm bool

var (
	flagMonitoringMode        string
	flagNoVerifySignature     bool
	flagSkipConnectivityCheck bool
	flagConnectivityCheckOnly bool
)

var installCmd = &cobra.Command{
	Use:   "install <method>",
	Short: "Install a Dynatrace ingestion method",
	Args:  cobra.MinimumNArgs(1),
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		// installCmd.PersistentPreRun overrides root's, so reproduce its behaviour here.
		cmd.Root().SilenceUsage = true
		logger.Init(debugFlag, verbosityFlag)
		logger.Verbose("logging: verbose")
		logger.Debug("logging: debug")
		featureflags.ApplyCLIOverrides(cmd.Flags())
		installer.AutoConfirm = installAutoConfirm
		fireInvokedEvent(cmd)
	},
}

var installOneAgentCmd = &cobra.Command{
	Use:   "oneagent",
	Short: "Install Dynatrace OneAgent on this host",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		hostProperties, err := oneAgentHostProperties(cmd)
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		envURL, accessTok, platformTok, err := getDtEnvironment()
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		classicTok, err := validateCredentials(envURL, accessTok, platformTok)
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		c, err := setupClientFromCreds(envURL, classicTok, platformTok)
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		quiet, _ := cmd.Flags().GetBool("quiet")
		hostGroup, _ := cmd.Flags().GetString("host-group")

		opts := oneagent.InstallOptions{
			DryRun:                installDryRun,
			MonitoringMode:        flagMonitoringMode,
			HostGroup:             hostGroup,
			HostProperties:        hostProperties,
			NoVerifySignature:     flagNoVerifySignature,
			SkipConnectivityCheck: flagSkipConnectivityCheck,
			ConnectivityCheckOnly: flagConnectivityCheckOnly,
			Quiet:                 quiet,
		}

		installer.ResetInstallTelemetry()
		if !installDryRun {
			// OneAgent has no install confirmation of its own, so the work time starts here.
			installer.StartInstallTimer()
		}
		installErr := oneagent.InstallOneAgentV2(c, opts)
		fireInstallEvents(cmd, installErr)
		if installErr != nil {
			if errors.Is(installErr, installer.ErrInstallCancelled) {
				return nil
			}
			return installErr
		}
		if !installDryRun {
			installer.WatchIngestWithEvent(envURL, platformTok, StartTime.UTC().Format(installer.IngestTimeFormat), buildWatchSnapshotEventCallback(cmd), buildWatchEventCallback(cmd))
		}
		return nil
	},
}

var installKubernetesCmd = &cobra.Command{
	Use:   "kubernetes",
	Short: "Deploy Dynatrace Operator on Kubernetes",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		envURL, accessTok, platformTok, err := getDtEnvironment()
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		classicTok, err := validateCredentials(envURL, accessTok, platformTok)
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		k8sInfo := analyzer.DetectKubernetes()
		clusterName := ""
		distro := k8sInfo.Distribution
		if k8sInfo.Available {
			clusterName = k8sInfo.Cluster
		}
		installer.ResetInstallTelemetry()
		installErr := k8s.InstallKubernetes(envURL, classicTok, clusterName, distro, installDryRun)
		fireInstallEvents(cmd, installErr)
		if installErr != nil {
			if errors.Is(installErr, installer.ErrInstallCancelled) {
				return nil
			}
			return installErr
		}
		if !installDryRun {
			installer.WatchIngestWithEvent(envURL, platformTok, StartTime.UTC().Format(installer.IngestTimeFormat), buildWatchSnapshotEventCallback(cmd), buildWatchEventCallback(cmd))
		}
		return nil
	},
}

// oneAgentHostProperties returns the validated --host-property values. Using
// the flag requires the oneagent-host-properties feature flag.
func oneAgentHostProperties(cmd *cobra.Command) ([]string, error) {
	props, _ := cmd.Flags().GetStringArray("host-property")
	if len(props) == 0 {
		return nil, nil
	}
	if !featureflags.IsEnabled(featureflags.OneAgentHostProperties) {
		return nil, fmt.Errorf("host properties are an experimental feature; enable them with --oneagent-host-properties or DTWIZ_ONEAGENT_HOST_PROPERTIES=true")
	}
	if err := oneagent.ValidateHostProperties(props); err != nil {
		return nil, err
	}
	return props, nil
}

var installDockerCmd = &cobra.Command{
	Use:    "docker",
	Short:  "Install Dynatrace OneAgent for Docker",
	Args:   cobra.NoArgs,
	Hidden: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if !featureflags.IsEnabled(featureflags.Experimental) {
			return fmt.Errorf("docker installation is an experimental feature; enable it with --experimental or DTWIZ_EXPERIMENTAL=true")
		}
		envURL, accessTok, platformTok, err := getDtEnvironment()
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		classicTok, err := validateCredentials(envURL, accessTok, platformTok)
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		installer.ResetInstallTelemetry()
		if !installDryRun {
			// Docker has no install confirmation, so the work time starts here.
			installer.StartInstallTimer()
		}
		installErr := installer.InstallDocker(envURL, classicTok, installDryRun)
		fireInstallEvents(cmd, installErr)
		if installErr != nil {
			return installErr
		}
		if !installDryRun {
			installer.WatchIngestWithEvent(envURL, platformTok, StartTime.UTC().Format(installer.IngestTimeFormat), buildWatchSnapshotEventCallback(cmd), buildWatchEventCallback(cmd))
		}
		return nil
	},
}

// installOtelCollectorWithProjectFn and watchIngestOtelFn are overridable in tests.
var (
	installOtelCollectorWithProjectFn = otel.InstallOtelCollectorWithProject
	watchIngestOtelFn                 = installer.WatchIngestOtelWithEvent
)

var installOtelCmd = &cobra.Command{
	Use:   "otel",
	Short: "Install OTel Collector and instrument your application",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		envURL, accessTok, platformTok, err := getDtEnvironment()
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		classicTok, err := validateCredentials(envURL, accessTok, platformTok)
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		installer.ResetInstallTelemetry()
		manualLang, installErr := installOtelCollectorWithProjectFn(envURL, classicTok, platformTok, otelProject, installDryRun)
		fireInstallEvents(cmd, installErr)
		if installErr != nil {
			if errors.Is(installErr, installer.ErrInstallCancelled) {
				return nil
			}
			return installErr
		}
		if !installDryRun {
			watchIngestOtelFn(envURL, platformTok, StartTime.UTC().Format(installer.IngestTimeFormat), manualLang, buildWatchSnapshotEventCallback(cmd), buildWatchEventCallback(cmd))
		}
		return nil
	},
}

var installOtelCollectorCmd = &cobra.Command{
	Use:   "otel-collector",
	Short: "Install the Dynatrace OpenTelemetry Collector only",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		envURL, accessTok, platformTok, err := getDtEnvironment()
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		classicTok, err := validateCredentials(envURL, accessTok, platformTok)
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		installer.ResetInstallTelemetry()
		installErr := otel.InstallOtelCollectorOnly(envURL, classicTok, platformTok, installDryRun)
		fireInstallEvents(cmd, installErr)
		if installErr != nil {
			if errors.Is(installErr, installer.ErrInstallCancelled) {
				return nil
			}
			return installErr
		}
		if !installDryRun {
			installer.WatchIngestWithEvent(envURL, platformTok, StartTime.UTC().Format(installer.IngestTimeFormat), buildWatchSnapshotEventCallback(cmd), buildWatchEventCallback(cmd))
		}
		return nil
	},
}

// watchIngestFn starts the post-install ingest watch; tests replace it.
var watchIngestFn = installer.WatchIngestWithEvent

// finishStandaloneOtelInstall is the shared tail of the standalone otel-<lang> handlers:
// it reports the install events, treats a declined install as a clean exit and starts
// the ingest watch after a real (non-dry-run) success.
func finishStandaloneOtelInstall(cmd *cobra.Command, envURL, platformTok string, installErr error) error {
	fireInstallEvents(cmd, installErr)
	if installErr != nil {
		if errors.Is(installErr, installer.ErrInstallCancelled) {
			return nil
		}
		return installErr
	}
	if !installDryRun {
		watchIngestFn(envURL, platformTok, StartTime.UTC().Format(installer.IngestTimeFormat), buildWatchSnapshotEventCallback(cmd), buildWatchEventCallback(cmd))
	}
	return nil
}

var otelProject string
var otelPythonServiceName string
var installOtelPythonCmd = &cobra.Command{
	Use:   "otel-python",
	Short: "Set up OpenTelemetry Python auto-instrumentation",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		envURL, accessTok, platformTok, err := getDtEnvironment()
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		classicTok, err := validateCredentials(envURL, accessTok, platformTok)
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		installer.ResetInstallTelemetry()
		installErr := otel.InstallOtelPython(envURL, classicTok, platformTok, otelPythonServiceName, otelProject, installDryRun)
		fireInstallEvents(cmd, installErr)
		if installErr != nil {
			if errors.Is(installErr, installer.ErrInstallCancelled) {
				return nil
			}
			return installErr
		}
		if !installDryRun {
			installer.WatchIngestWithEvent(envURL, platformTok, StartTime.UTC().Format(installer.IngestTimeFormat), buildWatchSnapshotEventCallback(cmd), buildWatchEventCallback(cmd))
		}
		return nil
	},
}

var otelNodeServiceName string
var installOtelNodeCmd = &cobra.Command{
	Use:   "otel-node",
	Short: "Set up OpenTelemetry Node.js auto-instrumentation",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		envURL, accessTok, platformTok, err := getDtEnvironment()
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		classicTok, err := validateCredentials(envURL, accessTok, platformTok)
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		installer.ResetInstallTelemetry()
		installErr := otel.InstallOtelNode(envURL, classicTok, platformTok, otelNodeServiceName, otelProject, installDryRun)
		return finishStandaloneOtelInstall(cmd, envURL, platformTok, installErr)
	},
}

var otelJavaServiceName string
var installOtelJavaCmd = &cobra.Command{
	Use:   "otel-java",
	Short: "Set up OpenTelemetry Java auto-instrumentation",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		envURL, accessTok, platformTok, err := getDtEnvironment()
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		classicTok, err := validateCredentials(envURL, accessTok, platformTok)
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		installer.ResetInstallTelemetry()
		installErr := otel.InstallOtelJava(envURL, classicTok, otelJavaServiceName, otelProject, installDryRun)
		fireInstallEvents(cmd, installErr)
		if installErr != nil {
			if errors.Is(installErr, installer.ErrInstallCancelled) {
				return nil
			}
			return installErr
		}
		if !installDryRun {
			installer.WatchIngestWithEvent(envURL, platformTok, StartTime.UTC().Format(installer.IngestTimeFormat), buildWatchSnapshotEventCallback(cmd), buildWatchEventCallback(cmd))
		}
		return nil
	},
}

var otelGoServiceName string
var installOtelGoCmd = &cobra.Command{
	Use:   "otel-go",
	Short: "Set up OpenTelemetry Go auto-instrumentation",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		envURL, accessTok, platformTok, err := getDtEnvironment()
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		classicTok, err := validateCredentials(envURL, accessTok, platformTok)
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		installer.ResetInstallTelemetry()
		installErr := otel.InstallOtelGo(envURL, classicTok, platformTok, otelGoServiceName, otelProject, installDryRun)
		return finishStandaloneOtelInstall(cmd, envURL, platformTok, installErr)
	},
}

var otelDotnetServiceName string
var installOtelDotnetCmd = &cobra.Command{
	Use:   "otel-dotnet",
	Short: "Set up OpenTelemetry .NET auto-instrumentation",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		envURL, accessTok, platformTok, err := getDtEnvironment()
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		classicTok, err := validateCredentials(envURL, accessTok, platformTok)
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		installer.ResetInstallTelemetry()
		installErr := otel.InstallOtelDotnet(envURL, classicTok, platformTok, otelDotnetServiceName, otelProject, installDryRun)
		return finishStandaloneOtelInstall(cmd, envURL, platformTok, installErr)
	},
}

var installAWSCmd = &cobra.Command{
	Use:   "aws",
	Short: "Set up Dynatrace AWS CloudFormation integration",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		envURL, _, platformTok, err := getDtEnvironment()
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		if err := checkPlatformToken(envURL, platformTok); err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		installer.ResetInstallTelemetry()
		installer.OnWatchSnapshot = buildWatchSnapshotEventCallback(cmd)
		installer.OnWatchComplete = buildWatchEventCallback(cmd)
		installErr := awspkg.InstallAWS(envURL, platformTok, installDryRun, StartTime.UTC().Format(installer.IngestTimeFormat))
		fireInstallEvents(cmd, installErr)
		if installErr != nil {
			if errors.Is(installErr, installer.ErrInstallCancelled) {
				return nil
			}
			return installErr
		}
		return nil
	},
}

var installAWSLambdaCmd = &cobra.Command{
	Use:   "aws-lambda",
	Short: "Install Dynatrace Lambda Layer on all functions",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		envURL, accessTok, platformTok, err := getDtEnvironment()
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		classicTok, err := validateCredentials(envURL, accessTok, platformTok)
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		installer.ResetInstallTelemetry()
		installErr := installer.InstallAWSLambda(envURL, classicTok, installDryRun, true)
		fireInstallEvents(cmd, installErr)
		if installErr != nil {
			if errors.Is(installErr, installer.ErrInstallCancelled) {
				return nil
			}
			return installErr
		}
		if !installDryRun {
			installer.WatchIngestWithEvent(envURL, platformTok, StartTime.UTC().Format(installer.IngestTimeFormat), buildWatchSnapshotEventCallback(cmd), buildWatchEventCallback(cmd))
		}
		return nil
	},
}

var installAzureCmd = &cobra.Command{
	Use:   "azure",
	Short: "Set up Dynatrace Azure Monitor integration",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		envURL, _, platformTok, err := getDtEnvironment()
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		if err := checkPlatformToken(envURL, platformTok); err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		installer.ResetInstallTelemetry()
		installer.OnWatchSnapshot = buildWatchSnapshotEventCallback(cmd)
		installer.OnWatchComplete = buildWatchEventCallback(cmd)
		installErr := azure.InstallAzure(envURL, platformTok, installDryRun, StartTime)
		fireInstallEvents(cmd, installErr)
		if installErr != nil {
			if errors.Is(installErr, installer.ErrInstallCancelled) {
				return nil
			}
			return installErr
		}
		return nil
	},
}

var installGCPCmd = &cobra.Command{
	Use:   "gcp",
	Short: "Set up Dynatrace Google Cloud Platform integration",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		envURL, _, platformTok, err := getDtEnvironment()
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		if err := checkPlatformToken(envURL, platformTok); err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		installer.ResetInstallTelemetry()
		installer.OnWatchSnapshot = buildWatchSnapshotEventCallback(cmd)
		installer.OnWatchComplete = buildWatchEventCallback(cmd)
		installErr := gcp.InstallGCP(envURL, platformTok, installDryRun, StartTime)
		fireInstallEvents(cmd, installErr)
		if installErr != nil {
			if errors.Is(installErr, installer.ErrInstallCancelled) {
				return nil
			}
			return installErr
		}
		return nil
	},
}

var installDemoCmd = &cobra.Command{
	Use:   "demo",
	Short: "Install the schnitzel demo app and set up Dynatrace OTel monitoring",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		envURL, accessTok, platformTok, err := getDtEnvironment()
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		classicTok, err := validateCredentials(envURL, accessTok, platformTok)
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		installer.ResetInstallTelemetry()
		installErr := otel.InstallDemo(envURL, classicTok, platformTok, installDryRun)
		fireInstallEvents(cmd, installErr)
		if installErr != nil {
			if errors.Is(installErr, installer.ErrInstallCancelled) {
				return nil
			}
			return installErr
		}
		if !installDryRun {
			installer.WatchIngestWithEvent(envURL, platformTok, StartTime.UTC().Format(installer.IngestTimeFormat), buildWatchSnapshotEventCallback(cmd), buildWatchEventCallback(cmd))
		}
		return nil
	},
}

func init() {
	installCmd.PersistentFlags().BoolVar(&installDryRun, "dry-run", false, "show what would be done without executing")
	installCmd.PersistentFlags().BoolVarP(&installAutoConfirm, "yes", "y", false, "skip confirmation prompts")

	installOtelCmd.Flags().StringVar(&otelProject, "project", "", "path to the project to instrument (skips interactive scan)")
	installOtelPythonCmd.Flags().StringVar(&otelProject, "project", "", "path to the Python project to instrument (skips interactive scan)")
	installOtelPythonCmd.Flags().StringVar(&otelPythonServiceName, "service-name", "", "OTEL_SERVICE_NAME for the instrumented application (default: my-service)")
	installOtelNodeCmd.Flags().StringVar(&otelProject, "project", "", "path to the Node.js project to instrument (skips interactive scan)")
	installOtelNodeCmd.Flags().StringVar(&otelNodeServiceName, "service-name", "", "OTEL_SERVICE_NAME for the instrumented application (default: my-service)")
	installOtelJavaCmd.Flags().StringVar(&otelProject, "project", "", "path to the Java project to instrument (skips interactive scan)")
	installOtelJavaCmd.Flags().StringVar(&otelJavaServiceName, "service-name", "", "OTEL_SERVICE_NAME for the instrumented application (default: my-service)")
	installOtelGoCmd.Flags().StringVar(&otelProject, "project", "", "path to the Go project to instrument (skips interactive scan)")
	installOtelGoCmd.Flags().StringVar(&otelGoServiceName, "service-name", "", "OTEL_SERVICE_NAME for the instrumented application (launched services keep names derived from their entrypoint)")
	installOtelDotnetCmd.Flags().StringVar(&otelProject, "project", "", "path to the .NET project to instrument (skips interactive scan)")
	installOtelDotnetCmd.Flags().StringVar(&otelDotnetServiceName, "service-name", "", "OTEL_SERVICE_NAME for the instrumented application (launched services keep names derived from their entrypoint)")

	installOneAgentCmd.Flags().Bool("quiet", false, "Suppress prompts and output; requires an elevated terminal on Windows")
	installOneAgentCmd.Flags().String("host-group", "", "Assign the host to a host group (--set-host-group)")
	installOneAgentCmd.Flags().StringArray("host-property", nil, "Assign a host property KEY or KEY=VALUE; repeatable (--set-host-property)")
	_ = installOneAgentCmd.Flags().MarkHidden("host-property")
	installOneAgentCmd.Flags().StringVar(&flagMonitoringMode, "monitoring-mode", string(oneagent.InstallModeFullStack), "OneAgent monitoring mode to pass to the installer")
	installOneAgentCmd.Flags().BoolVar(&flagNoVerifySignature, "no-verify-signature", false, "Skip installer signature verification (Linux only)")
	installOneAgentCmd.Flags().BoolVar(&flagSkipConnectivityCheck, "skip-connectivity-check", false, "Skip endpoint connectivity probe before installation")
	installOneAgentCmd.Flags().BoolVar(&flagConnectivityCheckOnly, "connectivity-check-only", false, "Run connectivity probe and exit without installing")
	installCmd.AddCommand(installOneAgentCmd)
	installCmd.AddCommand(installKubernetesCmd)
	installCmd.AddCommand(installDockerCmd)
	installCmd.AddCommand(installOtelCmd)
	installCmd.AddCommand(installOtelCollectorCmd)
	installCmd.AddCommand(installOtelPythonCmd)
	installCmd.AddCommand(installOtelNodeCmd)
	installCmd.AddCommand(installOtelJavaCmd)
	installCmd.AddCommand(installOtelGoCmd)
	installCmd.AddCommand(installOtelDotnetCmd)
	installCmd.AddCommand(installAWSCmd)
	installCmd.AddCommand(installAWSLambdaCmd)
	installCmd.AddCommand(installAzureCmd)
	installCmd.AddCommand(installGCPCmd)
	installCmd.AddCommand(installDemoCmd)

	// PersistentPreRun doesn't run for --help, so resolve the experimental flag here
	// to conditionally show the docker subcommand in help output.
	defaultInstallHelp := installCmd.HelpFunc()
	installCmd.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		featureflags.ApplyCLIOverrides(cmd.Flags())
		installDockerCmd.Hidden = !featureflags.IsEnabled(featureflags.Experimental)
		installOneAgentCmd.Flags().Lookup("host-property").Hidden = !featureflags.IsEnabled(featureflags.OneAgentHostProperties)
		defaultInstallHelp(cmd, args)
	})
}
