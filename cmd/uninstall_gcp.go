package cmd

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/gcp"
	"github.com/dynatrace-oss/dtwiz/pkg/selfmonitoring"
)

var uninstallGCPDynatraceOnly bool

var uninstallGCPCmd = &cobra.Command{
	Use:   "gcp",
	Short: "Remove the Dynatrace Google Cloud integration",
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
		if err := gcp.UninstallGCP(envURL, platformTok, uninstallDryRun, uninstallGCPDynatraceOnly); err != nil {
			if errors.Is(err, installer.ErrInstallCancelled) {
				fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepCancelled), err)
				return nil
			}
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		fireSelfMonitoringEvent(buildEventParams(cmd, selfmonitoring.StepCompleted))
		return nil
	},
}

func init() {
	uninstallGCPCmd.Flags().BoolVar(&uninstallGCPDynatraceOnly, gcp.DynatraceOnlyFlag, false,
		"remove only the Dynatrace connection and monitoring configuration, without gcloud (e.g. when the project was deleted); GCP resources are left in place")
	uninstallCmd.AddCommand(uninstallGCPCmd)
}
