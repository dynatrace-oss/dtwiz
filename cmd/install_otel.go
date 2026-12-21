package cmd

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel"
	"github.com/dynatrace-oss/dtwiz/pkg/selfmonitoring"
)

// installOtelCollectorWithProjectFn and watchIngestOtelFn are overridable in tests.
var (
	installOtelCollectorWithProjectFn = otel.InstallOtelCollectorWithProjectRuntime
	watchIngestOtelFn                 = installer.WatchIngestOtelWithEvent
)

var installOtelCmd = &cobra.Command{
	Use:   "otel",
	Short: "Install OTel Collector and instrument your application",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		// Validated before credentials so a wrong flag fails fast.
		runtimeID, err := otel.ResolveProjectRuntime(otelProject, otelRuntime)
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), runtimeFlagError(err))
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
		installer.ResetInstallTelemetry()
		followUp, installErr := installOtelCollectorWithProjectFn(envURL, classicTok, platformTok, otelProject, runtimeID, installDryRun)
		fireInstallEvents(cmd, installErr)
		if installErr != nil {
			if errors.Is(installErr, installer.ErrInstallCancelled) {
				return nil
			}
			return installErr
		}
		if !installDryRun {
			watchIngestOtelFn(envURL, platformTok, StartTime.UTC().Format(installer.IngestTimeFormat), followUp, buildWatchSnapshotEventCallback(cmd), buildWatchEventCallback(cmd))
		}
		return nil
	},
}

// runtimeFlagError is the telemetry error for a --runtime or --project value that
// ResolveProjectRuntime rejects. It is a user input problem, so it is reported as
// config_error; the error shown to the user stays the original one.
func runtimeFlagError(err error) error {
	field := "runtime"
	if errors.Is(err, otel.ErrRuntimeRequiresProject) {
		field = "project"
	}
	return &installer.ConfigError{MissingFields: []string{field}}
}

// finishStandaloneOtelInstall is the shared tail of the standalone otel-<lang> handlers:
// it reports the install events, treats a declined install as a clean exit and starts
// the ingest watch after a real (non-dry-run) success, with followUp in its footer.
func finishStandaloneOtelInstall(cmd *cobra.Command, envURL, platformTok string, followUp installer.FollowUp, installErr error) error {
	fireInstallEvents(cmd, installErr)
	if installErr != nil {
		if errors.Is(installErr, installer.ErrInstallCancelled) {
			return nil
		}
		return installErr
	}
	if !installDryRun {
		watchIngestOtelFn(envURL, platformTok, StartTime.UTC().Format(installer.IngestTimeFormat), followUp, buildWatchSnapshotEventCallback(cmd), buildWatchEventCallback(cmd))
	}
	return nil
}

var otelProject string
var otelRuntime string

func init() {
	installOtelCmd.Flags().StringVar(&otelProject, "project", "", "path to the project to instrument (skips interactive scan)")
	installOtelCmd.Flags().StringVar(&otelRuntime, "runtime", "", runtimeFlagUsage("runtime of the --project directory, instead of inferring it"))
	installCmd.AddCommand(installOtelCmd)
}
