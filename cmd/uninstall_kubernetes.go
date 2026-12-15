package cmd

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/analyzer"
	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	k8s "github.com/dynatrace-oss/dtwiz/pkg/installer/kubernetes"
	"github.com/dynatrace-oss/dtwiz/pkg/selfmonitoring"
)

var uninstallKubernetesCmd = &cobra.Command{
	Use:   "kubernetes",
	Short: "Remove Dynatrace Operator and DynaKube resources from Kubernetes",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		k8sInfo := analyzer.DetectKubernetesIdentity()
		if err := k8s.UninstallKubernetes(k8sInfo.Context, k8sInfo.Distribution, uninstallDryRun); err != nil {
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
	uninstallCmd.AddCommand(uninstallKubernetesCmd)
}
