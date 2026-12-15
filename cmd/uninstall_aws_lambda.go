package cmd

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/selfmonitoring"
)

var uninstallAWSLambdaCmd = &cobra.Command{
	Use:   "aws-lambda",
	Short: "Remove Dynatrace Lambda Layer from all functions",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := installer.UninstallAWSLambda(uninstallDryRun); err != nil {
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
	uninstallCmd.AddCommand(uninstallAWSLambdaCmd)
}
