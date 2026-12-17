package cmd

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel"
	"github.com/dynatrace-oss/dtwiz/pkg/selfmonitoring"
)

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
	installCmd.AddCommand(installDemoCmd)
}
