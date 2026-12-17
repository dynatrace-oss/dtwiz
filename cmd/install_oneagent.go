package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/oneagent"
	"github.com/dynatrace-oss/dtwiz/pkg/selfmonitoring"
)

var (
	flagMonitoringMode        string
	flagNoVerifySignature     bool
	flagSkipConnectivityCheck bool
	flagConnectivityCheckOnly bool
)

var installOneAgentCmd = &cobra.Command{
	Use:   "oneagent",
	Short: "Install Dynatrace OneAgent on this host",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		hostProperties, err := oneAgentHostProperties(cmd)
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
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
		c, err := setupClientFromCreds(envURL, classicTok, platformTok)
		if err != nil {
			fireSelfMonitoringEventWithError(buildEventParams(cmd, selfmonitoring.StepFailed), err)
			return err
		}
		quiet, _ := cmd.Flags().GetBool("quiet")
		hostGroup, _ := cmd.Flags().GetString("host-group")

		opts := oneagent.InstallOptions{
			DryRun:                installDryRun,
			MonitoringMode:        flagMonitoringMode,
			HostGroup:             hostGroup,
			HostProperties:        hostProperties,
			NoVerifySignature:     flagNoVerifySignature,
			SkipConnectivityCheck: flagSkipConnectivityCheck,
			ConnectivityCheckOnly: flagConnectivityCheckOnly,
			Quiet:                 quiet,
		}

		installer.ResetInstallTelemetry()
		if !installDryRun {
			// OneAgent has no install confirmation of its own, so the work time starts here.
			installer.StartInstallTimer()
		}
		installErr := oneagent.InstallOneAgentV2(c, opts)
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

// oneAgentHostProperties returns the validated --host-property values. Using
// the flag requires the oneagent-host-properties feature flag.
func oneAgentHostProperties(cmd *cobra.Command) ([]string, error) {
	props, _ := cmd.Flags().GetStringArray("host-property")
	if len(props) == 0 {
		return nil, nil
	}
	if !featureflags.IsEnabled(featureflags.OneAgentHostProperties) {
		return nil, fmt.Errorf("host properties are an experimental feature; enable them with --oneagent-host-properties or DTWIZ_ONEAGENT_HOST_PROPERTIES=true")
	}
	if err := oneagent.ValidateHostProperties(props); err != nil {
		return nil, err
	}
	return props, nil
}

func init() {
	installOneAgentCmd.Flags().Bool("quiet", false, "Suppress prompts and output; requires an elevated terminal on Windows")
	installOneAgentCmd.Flags().String("host-group", "", "Assign the host to a host group (--set-host-group)")
	installOneAgentCmd.Flags().StringArray("host-property", nil, "Assign a host property KEY or KEY=VALUE; repeatable (--set-host-property)")
	_ = installOneAgentCmd.Flags().MarkHidden("host-property")
	installOneAgentCmd.Flags().StringVar(&flagMonitoringMode, "monitoring-mode", string(oneagent.InstallModeFullStack), "OneAgent monitoring mode to pass to the installer")
	installOneAgentCmd.Flags().BoolVar(&flagNoVerifySignature, "no-verify-signature", false, "Skip installer signature verification (Linux only)")
	installOneAgentCmd.Flags().BoolVar(&flagSkipConnectivityCheck, "skip-connectivity-check", false, "Skip endpoint connectivity probe before installation")
	installOneAgentCmd.Flags().BoolVar(&flagConnectivityCheckOnly, "connectivity-check-only", false, "Run connectivity probe and exit without installing")
	installCmd.AddCommand(installOneAgentCmd)
}
