package cmd

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	awspkg "github.com/dynatrace-oss/dtwiz/pkg/installer/aws"
	"github.com/dynatrace-oss/dtwiz/pkg/selfmonitoring"
)

var uninstallAWSCmd = &cobra.Command{
	Use:   "aws",
	Short: "Remove the Dynatrace AWS CloudFormation stack and monitoring configuration",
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
		if err := awspkg.UninstallAWS(envURL, platformTok, uninstallDryRun); err != nil {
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
	uninstallCmd.AddCommand(uninstallAWSCmd)
}
