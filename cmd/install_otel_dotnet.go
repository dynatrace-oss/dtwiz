package cmd

import (
	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel"
	"github.com/dynatrace-oss/dtwiz/pkg/selfmonitoring"
)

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
		followUp, installErr := otel.InstallOtelDotnet(envURL, classicTok, platformTok, otelDotnetServiceName, otelProject, installDryRun)
		return finishStandaloneOtelInstall(cmd, envURL, platformTok, followUp, installErr)
	},
}

func init() {
	installOtelDotnetCmd.Flags().StringVar(&otelProject, "project", "", "path to the .NET project to instrument (skips interactive scan)")
	installOtelDotnetCmd.Flags().StringVar(&otelDotnetServiceName, "service-name", "", "OTEL_SERVICE_NAME for the instrumented application (launched services keep names derived from their entrypoint)")
	installCmd.AddCommand(installOtelDotnetCmd)
}
