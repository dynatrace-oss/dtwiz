package cmd

import (
	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/logger"
)

var uninstallDryRun bool
var uninstallAutoConfirm bool

var uninstallCmd = &cobra.Command{
	Use:   "uninstall <method>",
	Short: "Uninstall a Dynatrace ingestion method",
	Args:  cobra.MinimumNArgs(1),
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		// uninstallCmd.PersistentPreRun overrides root's, so reproduce its behaviour here.
		cmd.Root().SilenceUsage = true
		logger.Init(debugFlag, verbosityFlag)
		logger.Verbose("logging: verbose")
		logger.Debug("logging: debug")
		featureflags.ApplyCLIOverrides(cmd.Flags())
		installer.AutoConfirm = uninstallAutoConfirm
		fireInvokedEvent(cmd)
	},
}

func init() {
	uninstallCmd.PersistentFlags().BoolVar(&uninstallDryRun, "dry-run", false, "show what would be done without making changes")
	uninstallCmd.PersistentFlags().BoolVarP(&uninstallAutoConfirm, "yes", "y", false, "skip confirmation prompts")
}
