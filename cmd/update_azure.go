package cmd

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/azure"
	"github.com/dynatrace-oss/dtwiz/pkg/selfmonitoring"
)

var updateAzureCmd = &cobra.Command{
	Use:   "azure",
	Short: "Reconcile the Dynatrace Azure Monitor integration's monitoring configuration",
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
		installer.OnWatchSnapshot = buildWatchSnapshotEventCallback(cmd)
		installer.OnWatchComplete = buildWatchEventCallback(cmd)
		err = azure.UpdateAzure(envURL, platformTok, updateDryRun, StartTime)
		if err != nil {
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
	updateCmd.AddCommand(updateAzureCmd)
}
