package cmd

import (
	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel"
	"github.com/dynatrace-oss/dtwiz/pkg/selfmonitoring"
)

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
		followUp, installErr := otel.InstallOtelGo(envURL, classicTok, platformTok, otelGoServiceName, otelProject, installDryRun)
		return finishStandaloneOtelInstall(cmd, envURL, platformTok, followUp, installErr)
	},
}

func init() {
	installOtelGoCmd.Flags().StringVar(&otelProject, "project", "", "path to the Go project to instrument (skips interactive scan)")
	installOtelGoCmd.Flags().StringVar(&otelGoServiceName, "service-name", "", "OTEL_SERVICE_NAME for the instrumented application (launched services keep names derived from their entrypoint)")
	installCmd.AddCommand(installOtelGoCmd)
}
