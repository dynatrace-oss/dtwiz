package cmd

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/analyzer"
	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	k8s "github.com/dynatrace-oss/dtwiz/pkg/installer/kubernetes"
	"github.com/dynatrace-oss/dtwiz/pkg/selfmonitoring"
)

var installKubernetesCmd = &cobra.Command{
	Use:   "kubernetes",
	Short: "Deploy Dynatrace Operator on Kubernetes",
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
		k8sInfo := analyzer.DetectKubernetes()
		clusterName := ""
		distro := k8sInfo.Distribution
		if k8sInfo.Available {
			clusterName = k8sInfo.Cluster
		}
		installer.ResetInstallTelemetry()
		installErr := k8s.InstallKubernetes(envURL, classicTok, clusterName, distro, installDryRun)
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
	installCmd.AddCommand(installKubernetesCmd)
}
