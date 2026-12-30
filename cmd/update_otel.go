package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel"
	"github.com/dynatrace-oss/dtwiz/pkg/selfmonitoring"
)

var updateOtelConfigPath string

var updateOtelCmd = &cobra.Command{
	Use:    "otel",
	Short:  "Patch an existing OTel Collector config with the Dynatrace exporter",
	Args:   cobra.NoArgs,
	Hidden: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if !featureflags.IsEnabled(featureflags.Experimental) {
			return fmt.Errorf("otel update is an experimental feature; enable it with --experimental or DTWIZ_EXPERIMENTAL=true")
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
		var updateErr error
		if updateOtelConfigPath != "" {
			updateErr = otel.UpdateOtelConfig(updateOtelConfigPath, envURL, classicTok, platformTok, updateDryRun)
		} else {
			updateErr = otel.UpdateOtelConfigInteractive(envURL, classicTok, platformTok, updateDryRun)
		}
		if errors.Is(updateErr, installer.ErrInstallCancelled) || errors.Is(updateErr, otel.ErrUpToDate) {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepCancelled), updateErr)
			return nil
		}
		if updateErr != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), updateErr)
			return updateErr
		}
		fireSelfMonitoringEvent(buildEventParams(cmd, selfmonitoring.StepCompleted))
		return nil
	},
}

func init() {
	updateOtelCmd.Flags().StringVar(&updateOtelConfigPath, "config", "", "path to the existing OTel Collector config file to patch (prompts with running collector list when omitted)")
	updateCmd.AddCommand(updateOtelCmd)
}
