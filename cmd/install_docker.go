package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/selfmonitoring"
)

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

func init() {
	installCmd.AddCommand(installDockerCmd)
}
